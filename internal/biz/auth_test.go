package biz

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	"hoptrace/internal/conf"

	"google.golang.org/protobuf/types/known/durationpb"
)

type memUserRepo struct {
	next  uint
	users map[uint]*User
}

func newMemUserRepo() *memUserRepo { return &memUserRepo{next: 1, users: map[uint]*User{}} }
func (r *memUserRepo) Count(_ context.Context) (int64, error) {
	return int64(len(r.users)), nil
}
func (r *memUserRepo) List(_ context.Context) ([]*User, error) {
	var out []*User
	for _, u := range r.users {
		cp := *u
		out = append(out, &cp)
	}
	return out, nil
}
func (r *memUserRepo) Get(_ context.Context, id uint) (*User, error) {
	u, ok := r.users[id]
	if !ok {
		return nil, ErrUserNotFound
	}
	cp := *u
	return &cp, nil
}
func (r *memUserRepo) FindByUsername(_ context.Context, username string) (*User, error) {
	for _, u := range r.users {
		if u.Username == username {
			cp := *u
			return &cp, nil
		}
	}
	return nil, ErrUserNotFound
}
func (r *memUserRepo) Create(_ context.Context, u *User) (*User, error) {
	cp := *u
	cp.ID = r.next
	r.next++
	if cp.TokenVersion <= 0 {
		cp.TokenVersion = 1
	}
	r.users[cp.ID] = &cp
	out := cp
	return &out, nil
}
func (r *memUserRepo) Update(_ context.Context, u *User) (*User, error) {
	cp := *u
	r.users[cp.ID] = &cp
	out := cp
	return &out, nil
}
func (r *memUserRepo) UpdatePassword(_ context.Context, id uint, hash string, tokenVersion int) error {
	u, ok := r.users[id]
	if !ok {
		return ErrUserNotFound
	}
	u.PasswordHash = hash
	if tokenVersion > 0 {
		u.TokenVersion = tokenVersion
	}
	return nil
}
func (r *memUserRepo) Delete(_ context.Context, id uint) error {
	delete(r.users, id)
	return nil
}

type memAuditRepo struct {
	logs []*AuditLog
}

func (m *memAuditRepo) Create(_ context.Context, entry *AuditLog) error {
	cp := *entry
	cp.ID = uint(len(m.logs) + 1)
	m.logs = append(m.logs, &cp)
	return nil
}

func (m *memAuditRepo) List(_ context.Context, _ AuditFilter, _, _ int) ([]*AuditLog, int64, error) {
	return m.logs, int64(len(m.logs)), nil
}

func TestAuthLoginBcryptRevocationRateLimitAndOIDC(t *testing.T) {
	ctx := WithClientIP(context.Background(), "10.10.1.50")
	repo := newMemUserRepo()
	audit := &memAuditRepo{}
	uc, err := NewAuthUsecase(repo, audit, &conf.Security{
		AuthEnabled:       true,
		JwtSecret:         "unit-test-secret",
		JwtTtl:            durationpb.New(time.Hour),
		InitAdminUser:     "admin",
		InitAdminPassword: "secret123",
		LoginRateLimit:    3,
		Oidc: &conf.Security_OIDC{
			Enabled:      true,
			ProviderName: "集团统一认证",
			DefaultRole:  UserRoleOperator,
			MockMode:     true,
		},
	})
	if err != nil {
		t.Fatalf("NewAuthUsecase: %v", err)
	}

	// 1. 初始管理员采用 bcrypt 存储并登录成功
	tok, _, u, err := uc.Login(ctx, "admin", "secret123")
	if err != nil || tok == "" || u.Role != UserRoleAdmin {
		t.Fatalf("Login failed: err=%v tok=%q user=%+v", err, tok, u)
	}
	if !strings.HasPrefix(u.PasswordHash, "$2") {
		t.Fatalf("expected bcrypt hash, got %q", u.PasswordHash)
	}

	// 2. 校验 JWT 与修改密码后立即令旧 JWT 失效(TokenVersion 机制)
	claims, err := uc.ValidateToken(ctx, tok)
	if err != nil || claims.Username != "admin" {
		t.Fatalf("ValidateToken: err=%v claims=%+v", err, claims)
	}
	authCtx := WithClaims(ctx, claims)
	if err := uc.ChangePassword(authCtx, "secret123", "newpass456"); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if _, err := uc.ValidateToken(ctx, tok); err == nil {
		t.Fatal("expected old JWT to be revoked immediately after password change")
	}

	// 3. 旧版 s256$ 密码平滑校验并在登录后自动升级为 bcrypt
	salt := []byte("0123456789abcdef")
	dk := deriveLegacyKey([]byte("legacy789"), salt)
	legacyHash := fmt.Sprintf("s256$%s$%s", hex.EncodeToString(salt), hex.EncodeToString(dk))
	legacyUser, _ := repo.Create(ctx, &User{
		Username:     "legacy_op",
		DisplayName:  "老账号",
		PasswordHash: legacyHash,
		Role:         UserRoleOperator,
		AllowedSites: []string{"总部机房"},
	})
	opTok, _, loggedLegacy, err := uc.Login(ctx, "legacy_op", "legacy789")
	if err != nil || !strings.HasPrefix(loggedLegacy.PasswordHash, "$2") {
		t.Fatalf("expected legacy hash to upgrade to bcrypt: err=%v hash=%s", err, loggedLegacy.PasswordHash)
	}
	opClaims, _ := uc.ValidateToken(ctx, opTok)
	opCtx := WithClaims(ctx, opClaims)
	if err := CheckSiteAccess(opCtx, "总部机房"); err != nil {
		t.Fatalf("expected site access allowed: %v", err)
	}
	if err := CheckSiteAccess(opCtx, "上海分部"); err == nil {
		t.Fatal("expected unauthorized site to be rejected")
	}

	// 删除账号后其历史 JWT 立即失效
	if err := uc.DeleteUser(authCtx, legacyUser.ID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if _, err := uc.ValidateToken(ctx, opTok); err == nil {
		t.Fatal("expected deleted user token to fail validation")
	}

	// 4. 登录防暴力破解锁定
	for i := 0; i < 3; i++ {
		_, _, _, _ = uc.Login(ctx, "admin", "wrong")
	}
	if _, _, _, err := uc.Login(ctx, "admin", "newpass456"); err != ErrRateLimited {
		t.Fatalf("expected ErrRateLimited after 3 failed logins, got %v", err)
	}

	// 5. SSE 一次性短效票据
	ticket, _, err := uc.IssueSSETicket(authCtx)
	if err != nil || ticket == "" {
		t.Fatalf("IssueSSETicket: %v", err)
	}
	if _, err := uc.ConsumeSSETicket(ticket); err != nil {
		t.Fatalf("ConsumeSSETicket first use failed: %v", err)
	}
	if _, err := uc.ConsumeSSETicket(ticket); err == nil {
		t.Fatal("expected reused SSE ticket to fail")
	}

	// 6. OIDC 单点登录闭环
	oidcCfg, err := uc.GetOIDCConfig(ctx)
	if err != nil || !oidcCfg.Enabled || oidcCfg.State == "" {
		t.Fatalf("GetOIDCConfig: err=%v cfg=%+v", err, oidcCfg)
	}
	ssoTok, _, ssoUser, err := uc.OIDCCallback(ctx, "mock-code", oidcCfg.State, "zhangsan", "张三")
	if err != nil || ssoTok == "" || ssoUser.AuthSource != "oidc" || ssoUser.Role != UserRoleOperator {
		t.Fatalf("OIDCCallback failed: err=%v user=%+v", err, ssoUser)
	}

	// 7. SSRF 防护校验
	if err := ValidateWebhookURL("http://169.254.169.254/latest/meta-data/", false); err == nil {
		t.Fatal("expected cloud metadata IP to be blocked by SSRF guard")
	}
	if err := ValidateWebhookURL("http://127.0.0.1:8080/hook", false); err == nil {
		t.Fatal("expected loopback IP to be blocked by SSRF guard")
	}

	// 8. 审计日志已记录关键动作
	logs, total, _ := uc.ListAuditLogs(authCtx, AuditFilter{}, 1, 50)
	if total < 5 || len(logs) < 5 {
		t.Fatalf("expected audit logs recorded, got total=%d", total)
	}
}
