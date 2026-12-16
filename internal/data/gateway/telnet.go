package gateway

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"hoptrace/internal/biz"
)

// Telnet IAC 协议常量 (RFC 854 / 855 / 1073 / 1091)
const (
	iacSE   = 240
	iacSB   = 250
	iacWILL = 251
	iacWONT = 252
	iacDO   = 253
	iacDONT = 254
	iacIAC  = 255

	optEcho   = 1
	optSGA    = 3
	optTTYPE  = 24
	optNAWS   = 31
	ttypeIS   = 0
	ttypeSEND = 1
)

type telnetParams struct {
	LoginPrompt    string `json:"telnet_login_prompt"`
	PasswordPrompt string `json:"telnet_password_prompt"`
	Term           string `json:"term"`
	// Backspace 退格键映射策略: "bs"(默认，将 xterm.js 的 0x7F 转为 0x08 适配交换机/网络设备) / "del"(保持 0x7F)
	Backspace string `json:"backspace"`
}

type telnetStream struct {
	conn         net.Conn
	wmu          sync.Mutex
	cols         int
	rows         int
	term         string
	mapDelToBS   bool
	outPR        *io.PipeReader
	outPW        *io.PipeWriter
	closed       chan struct{}
	once         sync.Once

	// 可选自动登录状态
	username     string
	password     string
	sentUser     bool
	sentPass     bool
	loginRe      *regexp.Regexp
	passwordRe   *regexp.Regexp
	promptWindow []byte
}

func dialTelnet(ctx context.Context, req *biz.DialRequest) (biz.TerminalStream, error) {
	var params telnetParams
	if req.ParamsJSON != "" {
		_ = json.Unmarshal([]byte(req.ParamsJSON), &params)
	}
	term := params.Term
	if term == "" {
		term = "xterm-256color"
	}
	loginPattern := params.LoginPrompt
	if loginPattern == "" {
		loginPattern = `(?i)(login|username|user name)\s*:\s*$`
	}
	passPattern := params.PasswordPrompt
	if passPattern == "" {
		passPattern = `(?i)password\s*:\s*$`
	}
	loginRe, err := regexp.Compile(loginPattern)
	if err != nil {
		return nil, fmt.Errorf("invalid telnet login prompt regex: %w", err)
	}
	passRe, err := regexp.Compile(passPattern)
	if err != nil {
		return nil, fmt.Errorf("invalid telnet password prompt regex: %w", err)
	}

	hostPort := net.JoinHostPort(req.Address, strconv.Itoa(req.Port))
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", hostPort)
	if err != nil {
		return nil, fmt.Errorf("telnet dial %s: %w", hostPort, err)
	}

	cols := req.Cols
	if cols <= 0 {
		cols = 120
	}
	rows := req.Rows
	if rows <= 0 {
		rows = 36
	}
	pr, pw := io.Pipe()
	ts := &telnetStream{
		conn:       conn,
		cols:       cols,
		rows:       rows,
		term:       term,
		mapDelToBS: !strings.EqualFold(strings.TrimSpace(params.Backspace), "del"),
		outPR:      pr,
		outPW:      pw,
		closed:     make(chan struct{}),
		username:   req.Username,
		password:   req.Secret,
		loginRe:    loginRe,
		passwordRe: passRe,
	}

	go ts.readLoop()
	return ts, nil
}

func (t *telnetStream) Read(p []byte) (int, error) {
	return t.outPR.Read(p)
}

func (t *telnetStream) Write(p []byte) (int, error) {
	// 对用户输入中的 0xFF 做 IAC 转义；默认将 xterm.js 的退格键 0x7F(DEL) 映射为 0x08(BS) 以适配网络设备/Telnet 服务端
	var buf bytes.Buffer
	buf.Grow(len(p) + 4)
	for _, b := range p {
		if b == 0x7f && t.mapDelToBS {
			buf.WriteByte(0x08)
			continue
		}
		if b == iacIAC {
			buf.WriteByte(iacIAC)
		}
		buf.WriteByte(b)
	}
	t.wmu.Lock()
	defer t.wmu.Unlock()
	_, err := t.conn.Write(buf.Bytes())
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

func (t *telnetStream) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	t.wmu.Lock()
	defer t.wmu.Unlock()
	t.cols = cols
	t.rows = rows
	return t.sendNAWSLocked(cols, rows)
}

func (t *telnetStream) Close() error {
	var err error
	t.once.Do(func() {
		close(t.closed)
		err = t.conn.Close()
		_ = t.outPW.Close()
	})
	return err
}

func (t *telnetStream) writeRaw(b []byte) error {
	t.wmu.Lock()
	defer t.wmu.Unlock()
	_, err := t.conn.Write(b)
	return err
}

func (t *telnetStream) sendNAWSLocked(cols, rows int) error {
	var payload [4]byte
	binary.BigEndian.PutUint16(payload[0:2], uint16(cols))
	binary.BigEndian.PutUint16(payload[2:4], uint16(rows))
	var frame bytes.Buffer
	frame.Write([]byte{iacIAC, iacSB, optNAWS})
	for _, b := range payload {
		if b == iacIAC {
			frame.WriteByte(iacIAC)
		}
		frame.WriteByte(b)
	}
	frame.Write([]byte{iacIAC, iacSE})
	_, err := t.conn.Write(frame.Bytes())
	return err
}

func (t *telnetStream) handleCommand(cmd, opt byte) {
	switch cmd {
	case iacDO:
		switch opt {
		case optTTYPE, optSGA:
			_ = t.writeRaw([]byte{iacIAC, iacWILL, opt})
		case optNAWS:
			t.wmu.Lock()
			_, _ = t.conn.Write([]byte{iacIAC, iacWILL, optNAWS})
			_ = t.sendNAWSLocked(t.cols, t.rows)
			t.wmu.Unlock()
		default:
			_ = t.writeRaw([]byte{iacIAC, iacWONT, opt})
		}
	case iacWILL:
		switch opt {
		case optEcho, optSGA:
			_ = t.writeRaw([]byte{iacIAC, iacDO, opt})
		default:
			_ = t.writeRaw([]byte{iacIAC, iacDONT, opt})
		}
	case iacDONT:
		_ = t.writeRaw([]byte{iacIAC, iacWONT, opt})
	case iacWONT:
		_ = t.writeRaw([]byte{iacIAC, iacDONT, opt})
	}
}

func (t *telnetStream) handleSubneg(data []byte) {
	if len(data) >= 2 && data[0] == optTTYPE && data[1] == ttypeSEND {
		var resp bytes.Buffer
		resp.Write([]byte{iacIAC, iacSB, optTTYPE, ttypeIS})
		resp.WriteString(t.term)
		resp.Write([]byte{iacIAC, iacSE})
		_ = t.writeRaw(resp.Bytes())
	}
}

func (t *telnetStream) maybeAutoLogin(chunk []byte) {
	if t.username == "" && t.password == "" {
		return
	}
	if t.sentUser && (t.sentPass || t.password == "") {
		return
	}
	t.promptWindow = append(t.promptWindow, chunk...)
	if len(t.promptWindow) > 256 {
		t.promptWindow = t.promptWindow[len(t.promptWindow)-256:]
	}
	if !t.sentUser && t.username != "" && t.loginRe.Match(t.promptWindow) {
		t.sentUser = true
		t.promptWindow = nil
		_ = t.writeRaw([]byte(t.username + "\r\n"))
		return
	}
	if !t.sentPass && t.password != "" && t.passwordRe.Match(t.promptWindow) {
		t.sentPass = true
		t.promptWindow = nil
		_ = t.writeRaw([]byte(t.password + "\r\n"))
	}
}

// readLoop 解析 Telnet IAC 状态机，剥离控制字节，将纯终端数据写入管道。
func (t *telnetStream) readLoop() {
	defer func() {
		_ = t.outPW.Close()
	}()

	const (
		stateData = iota
		stateIAC
		stateCmd
		stateSB
		stateSBIAC
	)

	state := stateData
	var cmdByte byte
	var sbBuf []byte
	raw := make([]byte, 4096)

	for {
		n, err := t.conn.Read(raw)
		if n > 0 {
			out := make([]byte, 0, n)
			for _, b := range raw[:n] {
				switch state {
				case stateData:
					if b == iacIAC {
						state = stateIAC
					} else {
						out = append(out, b)
					}
				case stateIAC:
					switch b {
					case iacIAC:
						out = append(out, iacIAC)
						state = stateData
					case iacDO, iacDONT, iacWILL, iacWONT:
						cmdByte = b
						state = stateCmd
					case iacSB:
						sbBuf = sbBuf[:0]
						state = stateSB
					default:
						state = stateData
					}
				case stateCmd:
					t.handleCommand(cmdByte, b)
					state = stateData
				case stateSB:
					if b == iacIAC {
						state = stateSBIAC
					} else if len(sbBuf) < 256 {
						sbBuf = append(sbBuf, b)
					}
				case stateSBIAC:
					if b == iacSE {
						t.handleSubneg(sbBuf)
						state = stateData
					} else if b == iacIAC {
						if len(sbBuf) < 256 {
							sbBuf = append(sbBuf, iacIAC)
						}
						state = stateSB
					} else {
						state = stateData
					}
				}
			}
			if len(out) > 0 {
				if _, werr := t.outPW.Write(out); werr != nil {
					return
				}
				t.maybeAutoLogin(out)
			}
		}
		if err != nil {
			return
		}
	}
}
