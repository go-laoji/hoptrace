package snmpx

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"hoptrace/internal/biz"

	"github.com/gosnmp/gosnmp"
)

// PDU 表示一条 SNMP 返回的变量绑定。
type PDU struct {
	OID   string // 规范化为无前导点,例如 1.3.6.1.2.1.1.1.0
	Type  gosnmp.Asn1BER
	Value any
}

// Session 单设备 SNMP 会话抽象(便于测试与模拟器复用同一套解析代码)。
type Session interface {
	Get(ctx context.Context, oids []string) ([]PDU, error)
	Walk(ctx context.Context, rootOID string) ([]PDU, error)
	Close() error
}

// Dialer 根据 Target 建立 Session。
type Dialer interface {
	Dial(ctx context.Context, t biz.Target) (Session, error)
}

// VLANContextDialer 支持按 VLAN Context(SNMPv2c community@vlan 或 SNMPv3 ContextName)建立会话(如 Cisco Per-VLAN FDB)。
type VLANContextDialer interface {
	DialVLAN(ctx context.Context, t biz.Target, vlan int) (Session, error)
}

type v3EngineParam struct {
	engineID string
	boots    uint32
	timeVal  uint32
	savedAt  time.Time
}

// GoSNMPDialer 基于 gosnmp 的真实网络采集拨号器(含 SNMPv3 Engine 缓存与单设备 QPS 限速)。
type GoSNMPDialer struct {
	Timeout        time.Duration
	Retries        int
	MaxRepetitions uint32
	DeviceQPS      int

	mu      sync.RWMutex
	engines map[string]v3EngineParam
}

func (d *GoSNMPDialer) Dial(ctx context.Context, t biz.Target) (Session, error) {
	return d.dialWithVLAN(ctx, t, 0)
}

func (d *GoSNMPDialer) DialVLAN(ctx context.Context, t biz.Target, vlan int) (Session, error) {
	return d.dialWithVLAN(ctx, t, vlan)
}

func (d *GoSNMPDialer) dialWithVLAN(ctx context.Context, t biz.Target, vlan int) (Session, error) {
	if t.Credential == nil {
		return nil, fmt.Errorf("missing credential")
	}
	port := t.Port
	if port <= 0 {
		port = t.Credential.Port
	}
	if port <= 0 {
		port = 161
	}
	timeout := d.Timeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	retries := d.Retries
	if retries <= 0 {
		retries = 1
	}
	maxRep := d.MaxRepetitions
	if maxRep == 0 {
		maxRep = 25
	}

	g := &gosnmp.GoSNMP{
		Target:             t.IP,
		Port:               uint16(port),
		Timeout:            timeout,
		Retries:            retries,
		MaxRepetitions:     maxRep,
		ExponentialTimeout: false,
		Context:            ctx,
	}

	engineKey := fmt.Sprintf("%s:%d:%s", t.IP, port, t.Credential.Username)
	switch strings.ToLower(t.Credential.Version) {
	case "v3":
		g.Version = gosnmp.Version3
		g.SecurityModel = gosnmp.UserSecurityModel
		if vlan > 0 {
			g.ContextName = fmt.Sprintf("vlan-%d", vlan)
		}
		usp := &gosnmp.UsmSecurityParameters{
			UserName:                 t.Credential.Username,
			AuthenticationProtocol:   parseAuthProto(t.Credential.AuthProtocol),
			AuthenticationPassphrase: t.Credential.AuthPassword,
			PrivacyProtocol:          parsePrivProto(t.Credential.PrivProtocol),
			PrivacyPassphrase:        t.Credential.PrivPassword,
		}
		d.mu.RLock()
		if cached, ok := d.engines[engineKey]; ok && time.Since(cached.savedAt) < 30*time.Minute && cached.engineID != "" {
			usp.AuthoritativeEngineID = cached.engineID
			usp.AuthoritativeEngineBoots = cached.boots
			usp.AuthoritativeEngineTime = cached.timeVal
		}
		d.mu.RUnlock()
		switch {
		case usp.AuthenticationProtocol != gosnmp.NoAuth && usp.PrivacyProtocol != gosnmp.NoPriv:
			g.MsgFlags = gosnmp.AuthPriv
		case usp.AuthenticationProtocol != gosnmp.NoAuth:
			g.MsgFlags = gosnmp.AuthNoPriv
		default:
			g.MsgFlags = gosnmp.NoAuthNoPriv
		}
		g.SecurityParameters = usp
	default:
		g.Version = gosnmp.Version2c
		comm := t.Credential.Community
		if vlan > 0 {
			comm = fmt.Sprintf("%s@%d", comm, vlan)
		}
		g.Community = comm
	}

	if err := g.Connect(); err != nil {
		return nil, err
	}
	var minInterval time.Duration
	if d.DeviceQPS > 0 {
		minInterval = time.Second / time.Duration(d.DeviceQPS)
	}
	return &goSNMPSession{
		g:           g,
		dialer:      d,
		engineKey:   engineKey,
		minInterval: minInterval,
	}, nil
}

type goSNMPSession struct {
	g           *gosnmp.GoSNMP
	dialer      *GoSNMPDialer
	engineKey   string
	minInterval time.Duration
	lastOp      time.Time
}

func (s *goSNMPSession) pace(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.minInterval > 0 && !s.lastOp.IsZero() {
		wait := s.minInterval - time.Since(s.lastOp)
		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	s.lastOp = time.Now()
	return nil
}

func (s *goSNMPSession) cacheEngine() {
	if s.dialer == nil || s.g.Version != gosnmp.Version3 {
		return
	}
	usp, ok := s.g.SecurityParameters.(*gosnmp.UsmSecurityParameters)
	if !ok || usp.AuthoritativeEngineID == "" {
		return
	}
	s.dialer.mu.Lock()
	if s.dialer.engines == nil {
		s.dialer.engines = make(map[string]v3EngineParam)
	}
	s.dialer.engines[s.engineKey] = v3EngineParam{
		engineID: usp.AuthoritativeEngineID,
		boots:    usp.AuthoritativeEngineBoots,
		timeVal:  usp.AuthoritativeEngineTime,
		savedAt:  time.Now(),
	}
	s.dialer.mu.Unlock()
}

func (s *goSNMPSession) Get(ctx context.Context, oids []string) ([]PDU, error) {
	if err := s.pace(ctx); err != nil {
		return nil, err
	}
	s.g.Context = ctx
	pkt, err := s.g.Get(oids)
	if err != nil {
		return nil, err
	}
	s.cacheEngine()
	out := make([]PDU, 0, len(pkt.Variables))
	for _, v := range pkt.Variables {
		if v.Type == gosnmp.NoSuchObject || v.Type == gosnmp.NoSuchInstance || v.Type == gosnmp.EndOfMibView {
			continue
		}
		out = append(out, PDU{OID: strings.TrimPrefix(v.Name, "."), Type: v.Type, Value: v.Value})
	}
	return out, nil
}

func (s *goSNMPSession) Walk(ctx context.Context, rootOID string) ([]PDU, error) {
	if err := s.pace(ctx); err != nil {
		return nil, err
	}
	s.g.Context = ctx
	root := strings.TrimPrefix(rootOID, ".")
	var out []PDU
	collectFn := func(v gosnmp.SnmpPDU) error {
		if v.Type == gosnmp.NoSuchObject || v.Type == gosnmp.NoSuchInstance || v.Type == gosnmp.EndOfMibView {
			return nil
		}
		out = append(out, PDU{OID: strings.TrimPrefix(v.Name, "."), Type: v.Type, Value: v.Value})
		return nil
	}
	if s.g.Version == gosnmp.Version1 {
		err := s.g.Walk(root, collectFn)
		return out, err
	}
	err := s.g.BulkWalk(root, collectFn)
	// 部分老旧设备对 GetBulk 兼容不佳会返回协议错误; 但若是 UDP 超时/无响应则不再重复发起 GetNext, 避免耗时翻倍
	if err != nil && len(out) == 0 && ctx.Err() == nil && !isTimeoutErr(err) {
		out = nil
		if nextErr := s.g.Walk(root, collectFn); nextErr == nil {
			return out, nil
		}
	}
	return out, err
}

func isTimeoutErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "timeout") || strings.Contains(msg, "i/o timeout") || strings.Contains(msg, "deadline exceeded")
}

func (s *goSNMPSession) Close() error {
	if s.g.Conn != nil {
		return s.g.Conn.Close()
	}
	return nil
}

func parseAuthProto(s string) gosnmp.SnmpV3AuthProtocol {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "MD5":
		return gosnmp.MD5
	case "SHA", "SHA1":
		return gosnmp.SHA
	case "SHA224":
		return gosnmp.SHA224
	case "SHA256":
		return gosnmp.SHA256
	case "SHA384":
		return gosnmp.SHA384
	case "SHA512":
		return gosnmp.SHA512
	default:
		return gosnmp.NoAuth
	}
}

func parsePrivProto(s string) gosnmp.SnmpV3PrivProtocol {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "DES":
		return gosnmp.DES
	case "AES", "AES128":
		return gosnmp.AES
	case "AES192":
		return gosnmp.AES192
	case "AES192C", "AES-192-C":
		return gosnmp.AES192C
	case "AES256":
		return gosnmp.AES256
	case "AES256C", "AES-256-C":
		return gosnmp.AES256C
	default:
		return gosnmp.NoPriv
	}
}

// ---------- PDU 解码辅助 ----------

func pduString(p PDU) string {
	switch v := p.Value.(type) {
	case []byte:
		return strings.TrimSpace(string(v))
	case string:
		return strings.TrimSpace(v)
	default:
		return ""
	}
}

func pduBytes(p PDU) []byte {
	switch v := p.Value.(type) {
	case []byte:
		return v
	case string:
		return []byte(v)
	default:
		return nil
	}
}

func pduInt64(p PDU) int64 {
	return gosnmp.ToBigInt(p.Value).Int64()
}

func pduUint64(p PDU) uint64 {
	if v, ok := p.Value.(uint64); ok {
		return v
	}
	bi := gosnmp.ToBigInt(p.Value)
	if bi.Sign() < 0 {
		return 0
	}
	return bi.Uint64()
}

func pduOID(p PDU) string {
	switch v := p.Value.(type) {
	case string:
		return strings.TrimPrefix(v, ".")
	case []byte:
		return strings.TrimPrefix(string(v), ".")
	default:
		return ""
	}
}
