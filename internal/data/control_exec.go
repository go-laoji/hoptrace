package data

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hoptrace/internal/biz"
	"hoptrace/internal/conf"

	"github.com/gosnmp/gosnmp"
	"golang.org/x/crypto/ssh"
)

type controlExecutor struct {
	simulate bool
	creds    biz.CredentialRepo
	client   *http.Client
}

// NewControlExecutor 供测试与独立 Agent 使用。
func NewControlExecutor(c *conf.Collector) biz.ControlExecutor {
	return NewControlExecutorWithCreds(c, nil)
}

// NewControlExecutorWithCreds 根据 collector.simulate 返回模拟执行器或真实 NETCONF/SSH/SNMP 执行器。
func NewControlExecutorWithCreds(c *conf.Collector, creds biz.CredentialRepo) biz.ControlExecutor {
	var sim bool
	if c != nil {
		sim = c.GetSimulate()
	}
	return &controlExecutor{
		simulate: sim,
		creds:    creds,
		client:   &http.Client{Timeout: 10 * time.Second},
	}
}

func (e *controlExecutor) Execute(ctx context.Context, dev *biz.Device, cred *biz.WriteCredential, payload string, protocol string) (string, error) {
	if e.simulate || protocol == biz.ProtoSim {
		return fmt.Sprintf("[SIM %s -> %s (%s)] executed OK\n%s", protocol, dev.Name, dev.MgmtIP, payload), nil
	}
	if protocol == biz.ProtoSNMP {
		return e.execSNMPSet(ctx, dev, cred, payload)
	}
	if cred == nil {
		return "", fmt.Errorf("no write credential configured for protocol %s", protocol)
	}
	port := cred.Port
	if port <= 0 {
		if protocol == biz.ProtoNetconf {
			port = 830
		} else {
			port = 22
		}
	}
	conn, err := dialSSHContext(ctx, fmt.Sprintf("%s:%d", dev.MgmtIP, port), cred)
	if err != nil {
		return "", err
	}
	defer conn.Close()

	sess, err := conn.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()

	if protocol == biz.ProtoNetconf {
		return execNetconf(ctx, sess, payload)
	}
	return execSSHCLI(ctx, sess, dev.Vendor, cred.EnablePassword, payload)
}

func dialSSHContext(ctx context.Context, addr string, cred *biz.WriteCredential) (*ssh.Client, error) {
	var authMethods []ssh.AuthMethod
	if strings.TrimSpace(cred.PrivateKey) != "" {
		var signer ssh.Signer
		var err error
		if cred.Password != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(cred.PrivateKey), []byte(cred.Password))
		}
		if signer == nil {
			signer, err = ssh.ParsePrivateKey([]byte(cred.PrivateKey))
		}
		if err != nil {
			return nil, fmt.Errorf("parse ssh private key: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	}
	if cred.Password != "" {
		authMethods = append(authMethods, ssh.Password(cred.Password), ssh.KeyboardInteractive(func(_, _ string, questions []string, _ []bool) ([]string, error) {
			ans := make([]string, len(questions))
			for i := range questions {
				ans[i] = cred.Password
			}
			return ans, nil
		}))
	}
	if len(authMethods) == 0 {
		return nil, fmt.Errorf("ssh credential missing password or private key")
	}

	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	rawConn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(dialCtx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("ssh tcp dial %s: %w", addr, err)
	}
	_ = rawConn.SetDeadline(time.Now().Add(20 * time.Second))
	sshCfg := &ssh.ClientConfig{
		User:            cred.Username,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}
	c, chans, reqs, err := ssh.NewClientConn(rawConn, addr, sshCfg)
	if err != nil {
		_ = rawConn.Close()
		return nil, fmt.Errorf("ssh handshake %s: %w", addr, err)
	}
	_ = rawConn.SetDeadline(time.Time{})
	return ssh.NewClient(c, chans, reqs), nil
}

// execNetconf 通过 RFC 6242 NETCONF-over-SSH subsystem 下发 <rpc>, 支持等待服务端 <hello> 与 :candidate 自动 <commit/>。
func execNetconf(ctx context.Context, sess *ssh.Session, rpcBody string) (string, error) {
	if err := sess.RequestSubsystem("netconf"); err != nil {
		return "", fmt.Errorf("request netconf subsystem: %w", err)
	}
	stdin, err := sess.StdinPipe()
	if err != nil {
		return "", err
	}
	stdout, err := sess.StdoutPipe()
	if err != nil {
		return "", err
	}
	const delim = "]]>]]>"
	clientHello := `<?xml version="1.0" encoding="UTF-8"?><hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><capabilities><capability>urn:ietf:params:netconf:base:1.0</capability></capabilities></hello>` + delim
	if _, err := io.WriteString(stdin, clientHello); err != nil {
		return "", err
	}

	// 读取服务端 hello 以识别是否使用 candidate 库
	helloBuf := make([]byte, 16*1024)
	n, _ := stdout.Read(helloBuf)
	srvHello := string(helloBuf[:n])
	hasCandidate := strings.Contains(srvHello, ":candidate:1.0") && !strings.Contains(srvHello, ":writable-running:1.0")

	body := rpcBody
	if hasCandidate {
		body = strings.ReplaceAll(body, "<running/>", "<candidate/>")
	}
	var seq strings.Builder
	seq.WriteString(`<?xml version="1.0" encoding="UTF-8"?><rpc message-id="101" xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">` + body + `</rpc>` + delim)
	if hasCandidate {
		seq.WriteString(`<?xml version="1.0" encoding="UTF-8"?><rpc message-id="102" xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><commit/></rpc>` + delim)
	}
	seq.WriteString(`<?xml version="1.0" encoding="UTF-8"?><rpc message-id="103" xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><close-session/></rpc>` + delim)

	if _, err := io.WriteString(stdin, seq.String()); err != nil {
		return "", err
	}
	_ = stdin.Close()

	done := make(chan struct{})
	var raw []byte
	go func() {
		raw, _ = io.ReadAll(io.LimitReader(stdout, 256*1024))
		close(done)
	}()
	select {
	case <-ctx.Done():
		_ = sess.Close()
		return "", ctx.Err()
	case <-done:
	}

	resp := srvHello + string(raw)
	if strings.Contains(resp, "<rpc-error>") {
		return resp, fmt.Errorf("netconf rpc-error returned by device")
	}
	return string(raw), nil
}

// execSSHCLI 分配 PTY 伪终端、遵循 ctx 超时并校验交换机 CLI 报错输出。
func execSSHCLI(ctx context.Context, sess *ssh.Session, vendor, enablePwd, commands string) (string, error) {
	modes := ssh.TerminalModes{
		ssh.ECHO:          0,
		ssh.TTY_OP_ISPEED: 115200,
		ssh.TTY_OP_OSPEED: 115200,
	}
	_ = sess.RequestPty("vt100", 80, 200, modes)

	var out bytes.Buffer
	sess.Stdout = &out
	sess.Stderr = &out
	stdin, err := sess.StdinPipe()
	if err != nil {
		return "", err
	}
	if err := sess.Shell(); err != nil {
		return "", err
	}

	var script []string
	if enablePwd != "" {
		script = append(script, "enable", enablePwd)
	}
	switch strings.ToLower(strings.TrimSpace(vendor)) {
	case "ruijie", "cisco", "arista", "zte":
		script = append(script, "terminal length 0")
		script = append(script, strings.Split(commands, "\n")...)
		script = append(script, "end", "exit")
	default:
		script = append(script, "screen-length 0 temporary")
		script = append(script, strings.Split(commands, "\n")...)
		script = append(script, "return", "quit")
	}

	for _, line := range script {
		if ctx.Err() != nil {
			_ = sess.Close()
			return out.String(), ctx.Err()
		}
		if _, wErr := io.WriteString(stdin, line+"\n"); wErr != nil {
			return out.String(), wErr
		}
		time.Sleep(40 * time.Millisecond)
	}
	_ = stdin.Close()

	waitCh := make(chan error, 1)
	go func() { waitCh <- sess.Wait() }()
	select {
	case <-ctx.Done():
		_ = sess.Close()
		return out.String(), ctx.Err()
	case <-time.After(15 * time.Second):
		_ = sess.Close()
	case <-waitCh:
	}

	text := out.String()
	if cliErr := detectCLIError(text); cliErr != "" {
		return text, fmt.Errorf("device CLI error: %s", cliErr)
	}
	return text, nil
}

func detectCLIError(output string) string {
	lower := strings.ToLower(output)
	for _, pat := range []string{
		"% invalid input",
		"% incomplete command",
		"% ambiguous command",
		"error: unrecognized command",
		"error: wrong parameter",
		"syntax error",
		"^ error",
	} {
		if strings.Contains(lower, pat) {
			return pat
		}
	}
	return ""
}

// execSNMPSet 执行标准 SNMP Set 指令(支持端口开关 ifAdminStatus、端口描述 ifAlias 与 PoE 端口断电重启)。
func (e *controlExecutor) execSNMPSet(ctx context.Context, dev *biz.Device, wcred *biz.WriteCredential, payload string) (string, error) {
	var snmpCred *biz.Credential
	if e.creds != nil {
		cid := dev.CredentialID
		if wcred != nil && wcred.SNMPCredentialID > 0 {
			cid = wcred.SNMPCredentialID
		}
		if cid > 0 {
			snmpCred, _ = e.creds.Get(ctx, cid)
		}
	}
	port := dev.SNMPPort
	if wcred != nil && wcred.Port > 0 {
		port = wcred.Port
	}
	if port <= 0 {
		port = 161
	}

	g := &gosnmp.GoSNMP{
		Target:  dev.MgmtIP,
		Port:    uint16(port),
		Timeout: 5 * time.Second,
		Retries: 1,
		Version: gosnmp.Version2c,
		Context: ctx,
	}
	switch {
	case wcred != nil && wcred.Password != "":
		g.Community = wcred.Password
	case snmpCred != nil && snmpCred.Version == "v2c":
		g.Community = snmpCred.Community
	default:
		return "", fmt.Errorf("missing SNMP write community or credential")
	}

	if err := g.Connect(); err != nil {
		return "", err
	}
	defer func() {
		if g.Conn != nil {
			_ = g.Conn.Close()
		}
	}()

	var logs []string
	for _, raw := range strings.Split(payload, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		// 格式: SNMPSET <int|str> <oid> = <value>
		parts := strings.SplitN(strings.TrimPrefix(line, "SNMPSET "), "=", 2)
		if len(parts) != 2 {
			return "", fmt.Errorf("invalid SNMPSET line: %s", line)
		}
		left := strings.Fields(strings.TrimSpace(parts[0]))
		valStr := strings.TrimSpace(parts[1])
		if len(left) != 2 {
			return "", fmt.Errorf("invalid SNMPSET target: %s", line)
		}
		pdu := gosnmp.SnmpPDU{Name: "." + strings.TrimPrefix(left[1], ".")}
		if left[0] == "int" {
			iv, err := strconv.Atoi(valStr)
			if err != nil {
				return "", err
			}
			pdu.Type = gosnmp.Integer
			pdu.Value = iv
		} else {
			pdu.Type = gosnmp.OctetString
			pdu.Value = valStr
		}
		if _, err := g.Set([]gosnmp.SnmpPDU{pdu}); err != nil {
			return strings.Join(logs, "\n"), fmt.Errorf("snmp set %s: %w", pdu.Name, err)
		}
		logs = append(logs, fmt.Sprintf("SET %s = %s OK", pdu.Name, valStr))
		time.Sleep(150 * time.Millisecond)
	}
	return strings.Join(logs, "\n"), nil
}

// NotifyNAC 可选回调外部准入系统(iMaster NCE-Campus / RADIUS CoA / 802.1X Webhook)。
func (e *controlExecutor) NotifyNAC(ctx context.Context, webhookURL string, act *biz.ControlAction, rollback bool) (string, error) {
	if err := biz.ValidateWebhookURL(webhookURL, false); err != nil {
		return "", err
	}
	body, _ := json.Marshal(map[string]any{
		"event":       "hoptrace.nac.coa",
		"action":      act.Action,
		"rollback":    rollback,
		"device_id":   act.DeviceID,
		"device_name": act.DeviceName,
		"if_index":    act.IfIndex,
		"if_name":     act.IfName,
		"mac":         act.EndpointMAC,
		"param":       act.ParamValue,
		"operator":    act.ApprovedBy,
		"at":          time.Now().Unix(),
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
	}
	return fmt.Sprintf("HTTP %d", resp.StatusCode), nil
}
