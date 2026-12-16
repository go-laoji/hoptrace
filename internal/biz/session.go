package biz

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	SessionStatusPending    = "pending"
	SessionStatusActive     = "active"
	SessionStatusClosed     = "closed"
	SessionStatusTerminated = "terminated"
	SessionStatusFailed     = "failed"
)

// BastionOptions 堡垒机会话与录像运行参数。
type BastionOptions struct {
	RecordingsDir          string
	MaxSessions            int
	IdleTimeout            time.Duration
	MaxDuration            time.Duration
	TicketTTL              time.Duration
	RecordingRetentionDays int
}

func (o BastionOptions) withDefaults() BastionOptions {
	if strings.TrimSpace(o.RecordingsDir) == "" {
		o.RecordingsDir = "data/recordings"
	}
	if o.MaxSessions <= 0 {
		o.MaxSessions = 100
	}
	if o.IdleTimeout <= 0 {
		o.IdleTimeout = 30 * time.Minute
	}
	if o.MaxDuration <= 0 {
		o.MaxDuration = 8 * time.Hour
	}
	if o.TicketTTL <= 0 {
		o.TicketTTL = 60 * time.Second
	}
	if o.RecordingRetentionDays <= 0 {
		o.RecordingRetentionDays = 90
	}
	return o
}

// BastionSession 堡垒机终端会话审计 DO。
type BastionSession struct {
	ID              string
	Username        string
	Role            string
	AssetID         uint
	AssetName       string
	AssetAddress    string
	AccountName     string
	RemoteUsername  string
	Protocol        string // ssh / telnet
	Port            int
	ClientIP        string
	Status          string
	CloseReason     string
	RecordingPath   string
	RecordingSize   int64
	RecordingSHA256 string
	StartedAt       time.Time
	EndedAt         *time.Time
}

type SessionFilter struct {
	Status   string
	AssetID  uint
	Username string
	Protocol string
}

type CreateSessionInput struct {
	AssetID   uint
	Protocol  string
	Port      int
	AccountID uint
	Username  string
	Password  string
	Cols      int
	Rows      int
}

// SessionTicket 一次性内存连接票据(不落盘明文凭据)。
type SessionTicket struct {
	Ticket         string
	SessionID      string
	AssetID        uint
	AssetName      string
	Address        string
	Protocol       string
	Port           int
	ParamsJSON     string
	AccountName    string
	RemoteUsername string
	SecretType     string // password / ssh_key
	SecretValue    string
	Passphrase     string
	User           string
	Role           string
	ClientIP       string
	Cols           int
	Rows           int
	ExpiresAt      time.Time
}

// TerminalStream 远程终端双向流抽象(由 data/gateway 实现 SSH/Telnet)。
type TerminalStream interface {
	io.ReadWriteCloser
	Resize(cols, rows int) error
}

// DialRequest 网关拨号参数。
type DialRequest struct {
	AssetID    uint
	Address    string
	Protocol   string // ssh / telnet
	Port       int
	Username   string
	SecretType string // password / ssh_key
	Secret     string
	Passphrase string
	ParamsJSON string
	Cols       int
	Rows       int
	VerifyHost func(ctx context.Context, assetID uint, hostPort, keyType, pubKey, fingerprint string) error
}

// TerminalDialer 终端协议拨号器接口(反转依赖，由 data/gateway 实现)。
type TerminalDialer interface {
	Dial(ctx context.Context, req *DialRequest) (TerminalStream, error)
}

// SessionRecorder 会话录像流式写入器接口。
type SessionRecorder interface {
	Path() string
	WriteOutput(data []byte) error
	Close() (path string, size int64, shaHex string, err error)
}

// RecorderFactory 会话录像器工厂接口(由 data/gateway 实现)。
type RecorderFactory interface {
	Open(baseDir, sessionID, title string, cols, rows int) (SessionRecorder, error)
}

type SessionRepo interface {
	Create(ctx context.Context, s *BastionSession) error
	Update(ctx context.Context, s *BastionSession) error
	Get(ctx context.Context, id string) (*BastionSession, error)
	List(ctx context.Context, f SessionFilter, page, size int) ([]*BastionSession, int64, error)
}

type SessionUsecase struct {
	repo   SessionRepo
	assets *AssetUsecase
	vault  VaultRepo
	audit  AuditRepo
	opts   BastionOptions

	mu      sync.Mutex
	tickets map[string]*SessionTicket
	active  map[string]context.CancelFunc
}

func NewSessionUsecase(repo SessionRepo, assets *AssetUsecase, vault VaultRepo, audit AuditRepo, opts BastionOptions) *SessionUsecase {
	return &SessionUsecase{
		repo:    repo,
		assets:  assets,
		vault:   vault,
		audit:   audit,
		opts:    opts.withDefaults(),
		tickets: make(map[string]*SessionTicket),
		active:  make(map[string]context.CancelFunc),
	}
}

func (uc *SessionUsecase) Options() BastionOptions {
	return uc.opts
}

func (uc *SessionUsecase) ActiveCount() int {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	return len(uc.active)
}

func (uc *SessionUsecase) VerifyOrTrustHostKey(ctx context.Context, assetID uint, hostPort, keyType, pubKey, fingerprint string) error {
	return uc.assets.VerifyOrTrustHostKey(ctx, assetID, hostPort, keyType, pubKey, fingerprint)
}

// CreateSession 校验资产、解析凭据并签发一次性 WebSocket 连接票据。
func (uc *SessionUsecase) CreateSession(ctx context.Context, in CreateSessionInput) (*SessionTicket, error) {
	if in.AssetID == 0 {
		return nil, ErrSessionInvalid
	}
	asset, err := uc.assets.Get(ctx, in.AssetID)
	if err != nil {
		return nil, err
	}
	if !asset.Enabled {
		return nil, ErrSessionInvalid
	}

	proto := strings.ToLower(strings.TrimSpace(in.Protocol))
	port := in.Port
	var paramsJSON string
	for _, p := range asset.Protocols {
		if proto == "" || p.Protocol == proto {
			proto = p.Protocol
			if port <= 0 {
				port = p.Port
			}
			paramsJSON = p.ParamsJSON
			break
		}
	}
	if proto == "" {
		proto = ProtocolSSH
	}
	if proto != ProtocolSSH && proto != ProtocolTelnet {
		return nil, ErrSessionInvalid
	}
	if port <= 0 || port > 65535 {
		port = DefaultPortForProtocol(proto)
	}

	// 解析登录凭据：优先托管账号(从保险库解密，永不返回给前端)，否则使用手输凭据
	var accountName, remoteUser, secretType, secretVal, passphrase string
	if in.AccountID > 0 {
		var matched *AssetAccount
		for i := range asset.Accounts {
			if asset.Accounts[i].ID == in.AccountID {
				matched = &asset.Accounts[i]
				break
			}
		}
		if matched == nil {
			return nil, ErrSessionInvalid
		}
		accountName = matched.AccountName
		remoteUser = matched.Username
		if matched.Mode == AccountModeManaged && matched.SecretID > 0 && uc.vault != nil {
			sec, err := uc.vault.Get(ctx, matched.SecretID)
			if err != nil {
				return nil, err
			}
			if remoteUser == "" {
				remoteUser = sec.Username
			}
			secretType = sec.Type
			secretVal = sec.SecretValue
			passphrase = sec.Passphrase
		} else {
			secretType = SecretTypePassword
			secretVal = in.Password
		}
	} else {
		accountName = "manual"
		remoteUser = strings.TrimSpace(in.Username)
		secretType = SecretTypePassword
		secretVal = in.Password
	}
	if strings.TrimSpace(in.Username) != "" {
		remoteUser = strings.TrimSpace(in.Username)
	}
	if proto == ProtocolSSH && remoteUser == "" {
		return nil, ErrSessionInvalid
	}

	cols := in.Cols
	if cols <= 0 || cols > 500 {
		cols = 120
	}
	rows := in.Rows
	if rows <= 0 || rows > 200 {
		rows = 36
	}

	user := "local-admin"
	role := UserRoleAdmin
	if c, ok := ClaimsFromContext(ctx); ok && c.Username != "" {
		user = c.Username
		role = c.Role
	}
	clientIP := ClientIPFromContext(ctx)

	uc.mu.Lock()
	uc.cleanupExpiredTicketsLocked()
	if len(uc.active) >= uc.opts.MaxSessions {
		uc.mu.Unlock()
		return nil, ErrSessionLimitReached
	}
	uc.mu.Unlock()

	sessionID := uuid.NewString()
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	ticketStr := hex.EncodeToString(raw)
	now := time.Now()
	expiresAt := now.Add(uc.opts.TicketTTL)

	sess := &BastionSession{
		ID:             sessionID,
		Username:       user,
		Role:           role,
		AssetID:        asset.ID,
		AssetName:      asset.Name,
		AssetAddress:   asset.Address,
		AccountName:    accountName,
		RemoteUsername: remoteUser,
		Protocol:       proto,
		Port:           port,
		ClientIP:       clientIP,
		Status:         SessionStatusPending,
		StartedAt:      now,
	}
	if err := uc.repo.Create(ctx, sess); err != nil {
		return nil, err
	}

	t := &SessionTicket{
		Ticket:         ticketStr,
		SessionID:      sessionID,
		AssetID:        asset.ID,
		AssetName:      asset.Name,
		Address:        asset.Address,
		Protocol:       proto,
		Port:           port,
		ParamsJSON:     paramsJSON,
		AccountName:    accountName,
		RemoteUsername: remoteUser,
		SecretType:     secretType,
		SecretValue:    secretVal,
		Passphrase:     passphrase,
		User:           user,
		Role:           role,
		ClientIP:       clientIP,
		Cols:           cols,
		Rows:           rows,
		ExpiresAt:      expiresAt,
	}

	uc.mu.Lock()
	uc.tickets[ticketStr] = t
	uc.mu.Unlock()

	RecordAudit(ctx, uc.audit, "session.create", "bastion_session", sessionID, "ok",
		fmt.Sprintf("asset=%s(%s) proto=%s:%d account=%s", asset.Name, asset.Address, proto, port, accountName))
	return t, nil
}

// ConsumeTicket 原子消费一次性 ticket(防重放、校验有效期与来源 IP)。
func (uc *SessionUsecase) ConsumeTicket(ticket, clientIP string) (*SessionTicket, error) {
	ticket = strings.TrimSpace(ticket)
	if ticket == "" {
		return nil, ErrUnauthorized
	}
	uc.mu.Lock()
	uc.cleanupExpiredTicketsLocked()
	t, ok := uc.tickets[ticket]
	if ok {
		delete(uc.tickets, ticket)
	}
	uc.mu.Unlock()

	if !ok || time.Now().After(t.ExpiresAt) {
		return nil, ErrUnauthorized
	}
	if t.ClientIP != "" && clientIP != "" && !sameClientIP(t.ClientIP, clientIP) {
		return nil, ErrUnauthorized
	}
	return t, nil
}

func sameClientIP(a, b string) bool {
	if a == b {
		return true
	}
	ipA := net.ParseIP(a)
	ipB := net.ParseIP(b)
	if ipA != nil && ipB != nil && ipA.IsLoopback() && ipB.IsLoopback() {
		return true
	}
	return false
}

func (uc *SessionUsecase) cleanupExpiredTicketsLocked() {
	now := time.Now()
	for k, v := range uc.tickets {
		if now.After(v.ExpiresAt) {
			delete(uc.tickets, k)
		}
	}
}

func (uc *SessionUsecase) RegisterActive(sessionID string, cancel context.CancelFunc) bool {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	if len(uc.active) >= uc.opts.MaxSessions {
		return false
	}
	uc.active[sessionID] = cancel
	return true
}

func (uc *SessionUsecase) UnregisterActive(sessionID string) {
	uc.mu.Lock()
	delete(uc.active, sessionID)
	uc.mu.Unlock()
}

func (uc *SessionUsecase) MarkActive(ctx context.Context, sessionID, recordingPath string) error {
	s, err := uc.repo.Get(ctx, sessionID)
	if err != nil {
		return err
	}
	s.Status = SessionStatusActive
	s.RecordingPath = recordingPath
	return uc.repo.Update(ctx, s)
}

func (uc *SessionUsecase) MarkClosed(ctx context.Context, sessionID, status, reason, recPath string, recSize int64, recSHA string) error {
	s, err := uc.repo.Get(ctx, sessionID)
	if err != nil {
		return err
	}
	now := time.Now()
	// 若已被管理员强制断开，保留 terminated 状态
	if s.Status != SessionStatusTerminated {
		s.Status = status
	}
	if s.CloseReason == "" {
		s.CloseReason = reason
	}
	if recPath != "" {
		s.RecordingPath = recPath
	}
	if recSize > 0 {
		s.RecordingSize = recSize
	}
	if recSHA != "" {
		s.RecordingSHA256 = recSHA
	}
	s.EndedAt = &now
	return uc.repo.Update(ctx, s)
}

func (uc *SessionUsecase) List(ctx context.Context, f SessionFilter, page, size int) ([]*BastionSession, int64, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 200 {
		size = 50
	}
	return uc.repo.List(ctx, f, page, size)
}

func (uc *SessionUsecase) Get(ctx context.Context, id string) (*BastionSession, error) {
	if strings.TrimSpace(id) == "" {
		return nil, ErrSessionInvalid
	}
	return uc.repo.Get(ctx, id)
}

// Terminate 强制断开在线会话并记录审计日志。
func (uc *SessionUsecase) Terminate(ctx context.Context, id, reason string) error {
	s, err := uc.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "terminated by administrator"
	}
	uc.mu.Lock()
	cancel, running := uc.active[id]
	uc.mu.Unlock()

	now := time.Now()
	s.Status = SessionStatusTerminated
	s.CloseReason = reason
	s.EndedAt = &now
	if err := uc.repo.Update(ctx, s); err != nil {
		return err
	}
	if running && cancel != nil {
		cancel()
	}
	RecordAudit(ctx, uc.audit, "session.terminate", "bastion_session", id, "ok",
		fmt.Sprintf("asset=%s reason=%s running=%v", s.AssetName, reason, running))
	return nil
}
