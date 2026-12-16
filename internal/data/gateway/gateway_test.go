package gateway

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"hoptrace/internal/biz"

	"golang.org/x/crypto/ssh"
)

func TestAsciicastRecorder(t *testing.T) {
	dir := t.TempDir()
	rec, err := NewAsciicastRecorder(dir, "sess-001", "test-session", 100, 30)
	if err != nil {
		t.Fatalf("NewAsciicastRecorder failed: %v", err)
	}
	if err := rec.WriteOutput([]byte("hello bastion\r\n")); err != nil {
		t.Fatalf("WriteOutput failed: %v", err)
	}
	path, size, sha, err := rec.Close()
	if err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if size <= 0 || len(sha) != 64 {
		t.Fatalf("unexpected size=%d sha=%q", size, sha)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read cast file: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines (header + 1 frame), got %d", len(lines))
	}
	var hdr map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &hdr); err != nil {
		t.Fatalf("parse header: %v", err)
	}
	if hdr["version"].(float64) != 2 || hdr["width"].(float64) != 100 {
		t.Fatalf("unexpected header: %+v", hdr)
	}
}

func TestTelnetGateway_IACAndAutoLogin(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		// 发送 Telnet IAC 协商 + login 提示
		_, _ = conn.Write([]byte{iacIAC, iacDO, optNAWS, iacIAC, iacDO, optTTYPE})
		_, _ = conn.Write([]byte("Switch Login: "))
		br := bufio.NewReader(conn)
		// 跳过客户端返回的 IAC 字节，读取用户名行
		readLineClean := func() string {
			var line []byte
			for {
				b, err := br.ReadByte()
				if err != nil {
					return ""
				}
				if b == iacIAC {
					cmd, _ := br.ReadByte()
					if cmd == iacSB {
						for {
							sb, _ := br.ReadByte()
							if sb == iacIAC {
								se, _ := br.ReadByte()
								if se == iacSE {
									break
								}
							}
						}
					} else if cmd == iacWILL || cmd == iacWONT || cmd == iacDO || cmd == iacDONT {
						_, _ = br.ReadByte()
					}
					continue
				}
				if b == '\n' {
					return strings.TrimSpace(string(line))
				}
				if b != '\r' {
					line = append(line, b)
				}
			}
		}
		user := readLineClean()
		if user != "ops" {
			return
		}
		_, _ = conn.Write([]byte("Password: "))
		pass := readLineClean()
		if pass != "secret123" {
			return
		}
		_, _ = conn.Write([]byte("<HUAWEI>"))
		cmd := readLineClean()
		if cmd == "display version" {
			_, _ = conn.Write([]byte("VRP V200R022\r\n<HUAWEI>"))
		}
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	dialer := NewGatewayDialer()
	stream, err := dialer.Dial(context.Background(), &biz.DialRequest{
		Address:  host,
		Protocol: biz.ProtocolTelnet,
		Port:     port,
		Username: "ops",
		Secret:   "secret123",
		Cols:     120,
		Rows:     36,
	})
	if err != nil {
		t.Fatalf("dialTelnet failed: %v", err)
	}
	defer stream.Close()

	// 读取直到出现 <HUAWEI> 提示符
	buf := make([]byte, 0, 512)
	tmp := make([]byte, 256)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !strings.Contains(string(buf), "<HUAWEI>") {
		n, err := stream.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			break
		}
	}
	if !strings.Contains(string(buf), "<HUAWEI>") {
		t.Fatalf("expected <HUAWEI> prompt after auto-login, got %q", string(buf))
	}

	if err := stream.Resize(140, 40); err != nil {
		t.Fatalf("Resize failed: %v", err)
	}
	_, _ = stream.Write([]byte("display version\r\n"))
	out := make([]byte, 256)
	n, _ := stream.Read(out)
	if !strings.Contains(string(out[:n]), "VRP V200R022") {
		t.Fatalf("expected VRP output, got %q", string(out[:n]))
	}
}

func TestTelnetGateway_BackspaceMapping(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	ts := &telnetStream{conn: c1, mapDelToBS: true}
	gotCh := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 16)
		n, _ := c2.Read(buf)
		gotCh <- buf[:n]
	}()

	if _, err := ts.Write([]byte{'a', 'b', 0x7f, 'c'}); err != nil {
		t.Fatalf("Write failed: %v", err)
	}
	got := <-gotCh
	want := []byte{'a', 'b', 0x08, 'c'}
	if string(got) != string(want) {
		t.Fatalf("expected %x, got %x", want, got)
	}
}

func TestSSHGateway_PasswordAndTOFU(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	hostSigner, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}

	srvCfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if c.User() == "admin" && string(pass) == "pw123" {
				return nil, nil
			}
			return nil, io.EOF
		},
	}
	srvCfg.AddHostKey(hostSigner)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(raw net.Conn) {
				defer raw.Close()
				_, chans, reqs, err := ssh.NewServerConn(raw, srvCfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for newChan := range chans {
					if newChan.ChannelType() != "session" {
						_ = newChan.Reject(ssh.UnknownChannelType, "unknown")
						continue
					}
					ch, chReqs, err := newChan.Accept()
					if err != nil {
						return
					}
					go func() {
						defer ch.Close()
						for req := range chReqs {
							switch req.Type {
							case "pty-req", "window-change", "shell":
								_ = req.Reply(true, nil)
								if req.Type == "shell" {
									_, _ = ch.Write([]byte("SSH-READY$ "))
									go func() {
										b := make([]byte, 128)
										for {
											n, rerr := ch.Read(b)
											if n > 0 {
												_, _ = ch.Write(b[:n])
											}
											if rerr != nil {
												return
											}
										}
									}()
								}
							default:
								_ = req.Reply(false, nil)
							}
						}
					}()
				}
			}(c)
		}
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	var seenFP string
	verifyTOFU := func(_ context.Context, _ uint, _, _, _, fp string) error {
		if seenFP == "" {
			seenFP = fp
			return nil
		}
		if seenFP != fp {
			return biz.ErrHostKeyMismatch
		}
		return nil
	}

	dialer := NewGatewayDialer()
	stream, err := dialer.Dial(context.Background(), &biz.DialRequest{
		AssetID:    1,
		Address:    host,
		Protocol:   biz.ProtocolSSH,
		Port:       port,
		Username:   "admin",
		SecretType: biz.SecretTypePassword,
		Secret:     "pw123",
		Cols:       100,
		Rows:       30,
		VerifyHost: verifyTOFU,
	})
	if err != nil {
		t.Fatalf("dialSSH failed: %v", err)
	}
	defer stream.Close()

	if seenFP == "" {
		t.Fatal("expected TOFU callback to capture host key fingerprint")
	}
	buf := make([]byte, 128)
	n, err := stream.Read(buf)
	if err != nil || !strings.Contains(string(buf[:n]), "SSH-READY$") {
		t.Fatalf("unexpected ssh banner: n=%d err=%v out=%q", n, err, string(buf[:n]))
	}
	if err := stream.Resize(132, 40); err != nil {
		t.Fatalf("ssh Resize failed: %v", err)
	}

	// 模拟主机密钥被篡改，二次连接应被 TOFU 拒绝
	seenFP = "SHA256:tampered"
	if _, err := dialer.Dial(context.Background(), &biz.DialRequest{
		AssetID:    1,
		Address:    host,
		Protocol:   biz.ProtocolSSH,
		Port:       port,
		Username:   "admin",
		SecretType: biz.SecretTypePassword,
		Secret:     "pw123",
		VerifyHost: verifyTOFU,
	}); err == nil {
		t.Fatal("expected host key mismatch error")
	}
}
