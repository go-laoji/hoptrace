package gateway

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"hoptrace/internal/biz"

	"golang.org/x/crypto/ssh"
)

type sshParams struct {
	LegacyKEX bool   `json:"legacy_kex"`
	Term      string `json:"term"`
}

type sshStream struct {
	client  *ssh.Client
	session *ssh.Session
	stdin   io.WriteCloser
	stdout  io.Reader

	closeOnce sync.Once
}

func (s *sshStream) Read(p []byte) (int, error) {
	return s.stdout.Read(p)
}

func (s *sshStream) Write(p []byte) (int, error) {
	return s.stdin.Write(p)
}

func (s *sshStream) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	return s.session.WindowChange(rows, cols)
}

func (s *sshStream) Close() error {
	var firstErr error
	s.closeOnce.Do(func() {
		if s.stdin != nil {
			_ = s.stdin.Close()
		}
		if s.session != nil {
			_ = s.session.Close()
		}
		if s.client != nil {
			firstErr = s.client.Close()
		}
	})
	return firstErr
}

func dialSSH(ctx context.Context, req *biz.DialRequest) (biz.TerminalStream, error) {
	var params sshParams
	if req.ParamsJSON != "" {
		_ = json.Unmarshal([]byte(req.ParamsJSON), &params)
	}
	term := params.Term
	if term == "" {
		term = "xterm-256color"
	}

	var authMethods []ssh.AuthMethod
	switch req.SecretType {
	case biz.SecretTypeSSHKey:
		var signer ssh.Signer
		var err error
		if req.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(req.Secret), []byte(req.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(req.Secret))
		}
		if err != nil {
			return nil, fmt.Errorf("parse ssh private key: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	default:
		if req.Secret != "" {
			pwd := req.Secret
			authMethods = append(authMethods,
				ssh.Password(pwd),
				ssh.KeyboardInteractive(func(user, instruction string, questions []string, echos []bool) ([]string, error) {
					answers := make([]string, len(questions))
					for i := range questions {
						answers[i] = pwd
					}
					return answers, nil
				}),
			)
		}
	}

	hostPort := net.JoinHostPort(req.Address, strconv.Itoa(req.Port))
	hostKeyCB := ssh.HostKeyCallback(func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		if req.VerifyHost == nil {
			return nil
		}
		fp := ssh.FingerprintSHA256(key)
		pubB64 := base64.StdEncoding.EncodeToString(key.Marshal())
		return req.VerifyHost(ctx, req.AssetID, hostPort, key.Type(), pubB64, fp)
	})

	cfg := &ssh.ClientConfig{
		User:            req.Username,
		Auth:            authMethods,
		HostKeyCallback: hostKeyCB,
		Timeout:         10 * time.Second,
	}
	if params.LegacyKEX {
		cfg.Config = ssh.Config{
			KeyExchanges: []string{
				"curve25519-sha256",
				"curve25519-sha256@libssh.org",
				"ecdh-sha2-nistp256",
				"diffie-hellman-group14-sha256",
				"diffie-hellman-group14-sha1",
				"diffie-hellman-group-exchange-sha256",
				"diffie-hellman-group-exchange-sha1",
				"diffie-hellman-group1-sha1",
			},
			Ciphers: []string{
				"aes128-gcm@openssh.com",
				"aes256-gcm@openssh.com",
				"chacha20-poly1305@openssh.com",
				"aes128-ctr",
				"aes192-ctr",
				"aes256-ctr",
				"aes128-cbc",
				"3des-cbc",
			},
		}
		cfg.HostKeyAlgorithms = []string{
			ssh.KeyAlgoED25519,
			ssh.KeyAlgoECDSA256,
			ssh.KeyAlgoRSASHA256,
			ssh.KeyAlgoRSASHA512,
			ssh.KeyAlgoRSA,
		}
	}

	dialer := &net.Dialer{Timeout: 10 * time.Second}
	rawConn, err := dialer.DialContext(ctx, "tcp", hostPort)
	if err != nil {
		return nil, fmt.Errorf("tcp dial %s: %w", hostPort, err)
	}
	sshConn, chans, reqs, err := ssh.NewClientConn(rawConn, hostPort, cfg)
	if err != nil {
		_ = rawConn.Close()
		return nil, fmt.Errorf("ssh handshake %s: %w", hostPort, err)
	}
	client := ssh.NewClient(sshConn, chans, reqs)

	session, err := client.NewSession()
	if err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ssh new session: %w", err)
	}

	cols := req.Cols
	if cols <= 0 {
		cols = 120
	}
	rows := req.Rows
	if rows <= 0 {
		rows = 36
	}
	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := session.RequestPty(term, rows, cols, modes); err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, fmt.Errorf("ssh request pty: %w", err)
	}

	stdin, err := session.StdinPipe()
	if err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, err
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, err
	}
	stderr, err := session.StderrPipe()
	if err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, err
	}

	if err := session.Shell(); err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, fmt.Errorf("ssh start shell: %w", err)
	}

	// 合并 stdout 与 stderr 输出给终端
	pr, pw := io.Pipe()
	var wg sync.WaitGroup
	wg.Add(2)
	copyToPipe := func(r io.Reader) {
		defer wg.Done()
		_, _ = io.Copy(pw, r)
	}
	go copyToPipe(stdout)
	go copyToPipe(stderr)
	go func() {
		wg.Wait()
		_ = pw.Close()
	}()

	return &sshStream{
		client:  client,
		session: session,
		stdin:   stdin,
		stdout:  pr,
	}, nil
}
