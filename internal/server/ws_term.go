package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	nethttp "net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"hoptrace/internal/biz"

	"github.com/go-kratos/kratos/v3/log"
	"github.com/gorilla/websocket"
)

type wsControlMsg struct {
	Type string `json:"type"` // input / resize / ping
	Data string `json:"data,omitempty"`
	Cols int    `json:"cols,omitempty"`
	Rows int    `json:"rows,omitempty"`
}

func newTermUpgrader(corsOrigins []string) websocket.Upgrader {
	allowAll := len(corsOrigins) == 0
	originSet := make(map[string]bool, len(corsOrigins))
	for _, o := range corsOrigins {
		o = strings.TrimSpace(o)
		if o == "*" {
			allowAll = true
		}
		if o != "" {
			originSet[o] = true
		}
	}
	return websocket.Upgrader{
		ReadBufferSize:  8192,
		WriteBufferSize: 8192,
		CheckOrigin: func(r *nethttp.Request) bool {
			if allowAll {
				return true
			}
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if origin == "" {
				return true
			}
			return originSet[origin]
		},
	}
}

func requestClientIP(r *nethttp.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		if ip := strings.TrimSpace(strings.Split(xff, ",")[0]); ip != "" {
			return ip
		}
	}
	if xrip := strings.TrimSpace(r.Header.Get("X-Real-Ip")); xrip != "" {
		return xrip
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// wsTermHandler 处理 GET /api/v1/ws/term/{ticket}，建立 WebSocket <-> SSH/Telnet 双向终端桥接并落盘 asciicast v2 录像。
func wsTermHandler(
	sessionUC *biz.SessionUsecase,
	dialer biz.TerminalDialer,
	recFactory biz.RecorderFactory,
	corsOrigins []string,
) nethttp.Handler {
	upgrader := newTermUpgrader(corsOrigins)
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Error("wsTermHandler panic recovered", "err", rec)
			}
		}()

		const prefix = "/api/v1/ws/term/"
		ticketStr := strings.TrimPrefix(r.URL.Path, prefix)
		ticketStr = strings.Trim(ticketStr, "/")
		if ticketStr == "" || strings.Contains(ticketStr, "/") {
			nethttp.Error(w, "invalid ticket", nethttp.StatusBadRequest)
			return
		}

		clientIP := requestClientIP(r)
		ticket, err := sessionUC.ConsumeTicket(ticketStr, clientIP)
		if err != nil {
			nethttp.Error(w, "invalid or expired session ticket", nethttp.StatusUnauthorized)
			return
		}

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			_ = sessionUC.MarkClosed(context.Background(), ticket.SessionID, biz.SessionStatusFailed, "websocket upgrade failed: "+err.Error(), "", 0, "")
			return
		}
		defer conn.Close()

		var wsMu sync.Mutex
		writeWS := func(msgType int, data []byte) error {
			wsMu.Lock()
			defer wsMu.Unlock()
			_ = conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
			return conn.WriteMessage(msgType, data)
		}
		sendNotice := func(text string) {
			_ = writeWS(websocket.TextMessage, []byte(text))
		}

		opts := sessionUC.Options()
		sessCtx, cancel := context.WithTimeout(context.Background(), opts.MaxDuration)
		defer cancel()

		if !sessionUC.RegisterActive(ticket.SessionID, cancel) {
			sendNotice("\r\n\x1b[31m[HopTrace] Maximum concurrent sessions reached.\x1b[0m\r\n")
			_ = sessionUC.MarkClosed(context.Background(), ticket.SessionID, biz.SessionStatusFailed, "session limit reached", "", 0, "")
			return
		}
		defer sessionUC.UnregisterActive(ticket.SessionID)

		sendNotice(fmt.Sprintf("\x1b[36m[HopTrace] Connecting %s://%s:%d (%s) ...\x1b[0m\r\n",
			strings.ToUpper(ticket.Protocol), ticket.Address, ticket.Port, ticket.AssetName))

		dialCtx, dialCancel := context.WithTimeout(sessCtx, 15*time.Second)
		stream, err := dialer.Dial(dialCtx, &biz.DialRequest{
			AssetID:    ticket.AssetID,
			Address:    ticket.Address,
			Protocol:   ticket.Protocol,
			Port:       ticket.Port,
			Username:   ticket.RemoteUsername,
			SecretType: ticket.SecretType,
			Secret:     ticket.SecretValue,
			Passphrase: ticket.Passphrase,
			ParamsJSON: ticket.ParamsJSON,
			Cols:       ticket.Cols,
			Rows:       ticket.Rows,
			VerifyHost: sessionUC.VerifyOrTrustHostKey,
		})
		dialCancel()
		if err != nil {
			errMsg := fmt.Sprintf("\r\n\x1b[31m[HopTrace] Connection failed: %v\x1b[0m\r\n", err)
			sendNotice(errMsg)
			_ = sessionUC.MarkClosed(context.Background(), ticket.SessionID, biz.SessionStatusFailed, err.Error(), "", 0, "")
			return
		}
		defer stream.Close()

		title := fmt.Sprintf("%s (%s://%s:%d) by %s", ticket.AssetName, ticket.Protocol, ticket.Address, ticket.Port, ticket.User)
		var recorder biz.SessionRecorder
		recPath := ""
		if recFactory != nil {
			if rec, rerr := recFactory.Open(opts.RecordingsDir, ticket.SessionID, title, ticket.Cols, ticket.Rows); rerr == nil {
				recorder = rec
				recPath = rec.Path()
			} else {
				log.Warn("open session recorder failed", "session_id", ticket.SessionID, "err", rerr)
			}
		}

		_ = sessionUC.MarkActive(context.Background(), ticket.SessionID, recPath)
		if ticket.Protocol == biz.ProtocolTelnet {
			sendNotice("\x1b[33m[HopTrace] Warning: Telnet transmits in plaintext; session is being recorded.\x1b[0m\r\n")
		}

		var lastActivity atomic.Int64
		lastActivity.Store(time.Now().UnixNano())
		resetIdle := func() {
			lastActivity.Store(time.Now().UnixNano())
		}

		closeReason := "closed"
		var reasonMu sync.Mutex
		setReason := func(r string) {
			reasonMu.Lock()
			if closeReason == "closed" && r != "" {
				closeReason = r
			}
			reasonMu.Unlock()
		}

		// 监听超时与管理员强制断开(无锁原子时间戳，避免多 goroutine 并发 Reset time.Timer 竞态)
		go func() {
			checkInterval := 30 * time.Second
			if opts.IdleTimeout < checkInterval && opts.IdleTimeout > 0 {
				checkInterval = opts.IdleTimeout / 2
				if checkInterval < 50*time.Millisecond {
					checkInterval = 50 * time.Millisecond
				}
			}
			ticker := time.NewTicker(checkInterval)
			defer ticker.Stop()
			for {
				select {
				case <-sessCtx.Done():
					setReason("session ended or terminated")
					sendNotice("\r\n\x1b[33m[HopTrace] Session closed by server.\x1b[0m\r\n")
					_ = stream.Close()
					_ = conn.Close()
					return
				case <-ticker.C:
					idleFor := time.Since(time.Unix(0, lastActivity.Load()))
					if idleFor >= opts.IdleTimeout {
						setReason("idle timeout")
						sendNotice("\r\n\x1b[33m[HopTrace] Session closed due to idle timeout.\x1b[0m\r\n")
						cancel()
						_ = stream.Close()
						_ = conn.Close()
						return
					}
				}
			}
		}()

		// 远程设备 -> 浏览器 + 录像
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer cancel()
			buf := make([]byte, 8192)
			for {
				n, rerr := stream.Read(buf)
				if n > 0 {
					resetIdle()
					chunk := make([]byte, n)
					copy(chunk, buf[:n])
					if recorder != nil {
						_ = recorder.WriteOutput(chunk)
					}
					if werr := writeWS(websocket.BinaryMessage, chunk); werr != nil {
						setReason("client disconnected")
						return
					}
				}
				if rerr != nil {
					setReason("remote closed")
					return
				}
			}
		}()

		// 浏览器 -> 远程设备
		for {
			msgType, payload, rerr := conn.ReadMessage()
			if rerr != nil {
				setReason("client disconnected")
				cancel()
				break
			}
			resetIdle()
			if msgType == websocket.TextMessage && len(payload) > 0 && payload[0] == '{' {
				var ctrl wsControlMsg
				if jerr := json.Unmarshal(payload, &ctrl); jerr == nil && ctrl.Type != "" {
					switch ctrl.Type {
					case "resize":
						_ = stream.Resize(ctrl.Cols, ctrl.Rows)
					case "ping":
						_ = writeWS(websocket.TextMessage, []byte(`{"type":"pong"}`))
					case "input":
						if ctrl.Data != "" {
							_, _ = stream.Write([]byte(ctrl.Data))
						}
					}
					continue
				}
			}
			if len(payload) > 0 {
				if _, werr := stream.Write(payload); werr != nil {
					setReason("remote write error")
					cancel()
					break
				}
			}
		}

		_ = stream.Close()
		wg.Wait()

		var recSize int64
		var recSHA string
		if recorder != nil {
			recPath, recSize, recSHA, _ = recorder.Close()
		}
		reasonMu.Lock()
		finalReason := closeReason
		reasonMu.Unlock()
		_ = sessionUC.MarkClosed(context.Background(), ticket.SessionID, biz.SessionStatusClosed, finalReason, recPath, recSize, recSHA)
	})
}

// sessionRecordingHandler 处理 GET /api/v1/sessions/{id}/recording，返回 asciicast v2 (.cast) 录像。
func sessionRecordingHandler(sessionUC *biz.SessionUsecase, authUC *biz.AuthUsecase) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if r.Method != nethttp.MethodGet {
			nethttp.Error(w, "method not allowed", nethttp.StatusMethodNotAllowed)
			return
		}
		var claims *biz.AuthClaims
		if authUC != nil && authUC.Enabled() {
			tok := strings.TrimSpace(r.URL.Query().Get("token"))
			if tok == "" {
				if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
					tok = strings.TrimPrefix(h, "Bearer ")
				}
			}
			c, err := authUC.ValidateToken(r.Context(), tok)
			if err != nil {
				nethttp.Error(w, "unauthorized", nethttp.StatusUnauthorized)
				return
			}
			claims = c
			r = r.WithContext(biz.WithClaims(r.Context(), c))
		}

		const prefix = "/api/v1/sessions/"
		const suffix = "/recording"
		if !strings.HasPrefix(r.URL.Path, prefix) || !strings.HasSuffix(r.URL.Path, suffix) {
			nethttp.NotFound(w, r)
			return
		}
		sessionID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, prefix), suffix)
		sessionID = strings.Trim(sessionID, "/")
		if sessionID == "" || strings.Contains(sessionID, "/") {
			nethttp.NotFound(w, r)
			return
		}

		sess, err := sessionUC.Get(r.Context(), sessionID)
		if err != nil || sess.RecordingPath == "" {
			nethttp.NotFound(w, r)
			return
		}
		if claims != nil && claims.Role != biz.UserRoleAdmin && sess.Username != claims.Username {
			nethttp.Error(w, "forbidden", nethttp.StatusForbidden)
			return
		}
		// 防止路径穿越：确保录像文件位于配置的 recordings_dir 之下
		baseDir, err := filepath.Abs(sessionUC.Options().RecordingsDir)
		if err != nil {
			nethttp.Error(w, "internal error", nethttp.StatusInternalServerError)
			return
		}
		targetPath, err := filepath.Abs(sess.RecordingPath)
		if err != nil || !strings.HasPrefix(targetPath, baseDir+string(filepath.Separator)) {
			nethttp.Error(w, "forbidden recording path", nethttp.StatusForbidden)
			return
		}
		if _, err := os.Stat(targetPath); err != nil {
			nethttp.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/x-asciicast; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s.cast"`, sessionID))
		nethttp.ServeFile(w, r, targetPath)
	})
}
