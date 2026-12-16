package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"hoptrace/internal/biz"
	"hoptrace/internal/conf"
	"hoptrace/internal/data"
	"hoptrace/internal/data/gateway"

	"github.com/gorilla/websocket"
)

type mockDialer struct {
	lastCols int
	lastRows int
	mu       sync.Mutex
}

type echoStream struct {
	inR  *io.PipeReader
	inW  *io.PipeWriter
	outR *io.PipeReader
	outW *io.PipeWriter
	mu   sync.Mutex
	cols int
	rows int
}

func newEchoStream() *echoStream {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	es := &echoStream{inR: inR, inW: inW, outR: outR, outW: outW}
	go func() {
		defer outW.Close()
		_, _ = outW.Write([]byte("WELCOME-MOCK\r\n"))
		buf := make([]byte, 512)
		for {
			n, err := inR.Read(buf)
			if n > 0 {
				_, _ = outW.Write(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	return es
}

func (e *echoStream) Read(p []byte) (int, error)  { return e.outR.Read(p) }
func (e *echoStream) Write(p []byte) (int, error) { return e.inW.Write(p) }
func (e *echoStream) Resize(cols, rows int) error {
	e.mu.Lock()
	e.cols, e.rows = cols, rows
	e.mu.Unlock()
	return nil
}
func (e *echoStream) Close() error {
	_ = e.inW.Close()
	_ = e.outW.Close()
	return nil
}

func (m *mockDialer) Dial(_ context.Context, req *biz.DialRequest) (biz.TerminalStream, error) {
	m.mu.Lock()
	m.lastCols, m.lastRows = req.Cols, req.Rows
	m.mu.Unlock()
	return newEchoStream(), nil
}

func TestWSTermHandler_EndToEndAndRecording(t *testing.T) {
	d, cleanup, err := data.NewData(&conf.Data{
		Database: &conf.Data_Database{Driver: "sqlite", Source: ":memory:", AutoMigrate: true},
	}, &conf.Security{SecretKey: "ws-test-strong-key", RequireSecretKey: true})
	if err != nil {
		t.Fatalf("NewData: %v", err)
	}
	defer cleanup()

	recDir := t.TempDir()
	vaultRepo := data.NewVaultRepo(d)
	assetRepo := data.NewAssetRepo(d)
	sessRepo := data.NewSessionRepo(d)
	auditRepo := data.NewAuditRepo(d)

	assetUC := biz.NewAssetUsecase(assetRepo, nil, vaultRepo, auditRepo)
	sessUC := biz.NewSessionUsecase(sessRepo, assetUC, vaultRepo, auditRepo, biz.BastionOptions{
		RecordingsDir: recDir,
		MaxSessions:   5,
		IdleTimeout:   5 * time.Minute,
		MaxDuration:   10 * time.Minute,
		TicketTTL:     60 * time.Second,
	})

	ctx := biz.WithClaims(context.Background(), &biz.AuthClaims{Username: "ops1", Role: biz.UserRoleOperator})
	asset, err := assetUC.Save(ctx, &biz.Asset{
		Name:      "MOCK-SW",
		Address:   "127.0.0.1",
		OSType:    "huawei",
		Enabled:   true,
		Protocols: []biz.AssetProtocol{{Protocol: biz.ProtocolSSH, Port: 22}},
	})
	if err != nil {
		t.Fatalf("save asset: %v", err)
	}

	ticket, err := sessUC.CreateSession(ctx, biz.CreateSessionInput{
		AssetID:  asset.ID,
		Protocol: biz.ProtocolSSH,
		Username: "admin",
		Password: "pw",
		Cols:     100,
		Rows:     30,
	})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/api/v1/ws/term/", wsTermHandler(sessUC, &mockDialer{}, gateway.NewRecorderFactory(), nil))
	mux.Handle("/api/v1/sessions/", sessionRecordingHandler(sessUC, nil))
	ts := httptest.NewServer(mux)
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/v1/ws/term/" + ticket.Ticket
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}

	// 验证二次复用同一个 ticket 被拒绝
	if _, resp, err := websocket.DefaultDialer.Dial(wsURL, nil); err == nil || (resp != nil && resp.StatusCode != http.StatusUnauthorized) {
		t.Fatalf("expected 401 on ticket replay, err=%v resp=%v", err, resp)
	}

	// 发送 resize 与输入
	if err := conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"resize","cols":120,"rows":40}`)); err != nil {
		t.Fatalf("send resize: %v", err)
	}
	if err := conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"input","data":"uname -a\r"}`)); err != nil {
		t.Fatalf("send input: %v", err)
	}

	var received strings.Builder
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	for i := 0; i < 6; i++ {
		_, msg, rerr := conn.ReadMessage()
		if rerr != nil {
			break
		}
		received.Write(msg)
		if strings.Contains(received.String(), "uname -a") {
			break
		}
	}
	if !strings.Contains(received.String(), "uname -a") {
		t.Fatalf("expected echoed input, got %q", received.String())
	}
	_ = conn.Close()

	// 等待会话落盘关闭
	var sess *biz.BastionSession
	for i := 0; i < 30; i++ {
		sess, _ = sessUC.Get(context.Background(), ticket.SessionID)
		if sess != nil && sess.Status == biz.SessionStatusClosed && sess.RecordingSize > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if sess == nil || sess.Status != biz.SessionStatusClosed || sess.RecordingSize == 0 || sess.RecordingSHA256 == "" {
		t.Fatalf("unexpected closed session state: %+v", sess)
	}

	// 下载录像文件验证
	resp, err := http.Get(ts.URL + "/api/v1/sessions/" + ticket.SessionID + "/recording")
	if err != nil {
		t.Fatalf("get recording: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 recording, got %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), `"version":2`) || !strings.Contains(string(body), "uname -a") {
		t.Fatalf("unexpected asciicast content: %s", string(body))
	}
}
