package biz

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/conf"

	"github.com/go-kratos/kratos/v3/errors"
	"golang.org/x/crypto/bcrypt"
)

// 用户角色
const (
	UserRoleAdmin    = "admin"
	UserRoleOperator = "operator"
	UserRoleViewer   = "viewer"
)

var (
	ErrUnauthorized       = errors.Unauthorized(v1.ErrorReason_UNAUTHORIZED.String(), "authentication required")
	ErrForbidden          = errors.Forbidden(v1.ErrorReason_FORBIDDEN.String(), "permission denied")
	ErrInvalidCredentials = errors.Unauthorized(v1.ErrorReason_INVALID_CREDENTIALS.String(), "invalid username or password")
	ErrUserNotFound       = errors.NotFound(v1.ErrorReason_USER_NOT_FOUND.String(), "user not found")
	ErrUserAlreadyExists  = errors.Conflict(v1.ErrorReason_USER_ALREADY_EXISTS.String(), "username already exists")
)

// User 平台用户 DO。
type User struct {
	ID           uint
	Username     string
	DisplayName  string
	PasswordHash string
	Role         string // admin / operator / viewer
	TokenVersion int
	AllowedSites []string
	AuthSource   string // local / oidc
	CreatedAt    time.Time
}

// UserRepo 用户仓储接口。
type UserRepo interface {
	Count(ctx context.Context) (int64, error)
	List(ctx context.Context) ([]*User, error)
	Get(ctx context.Context, id uint) (*User, error)
	FindByUsername(ctx context.Context, username string) (*User, error)
	Create(ctx context.Context, u *User) (*User, error)
	Update(ctx context.Context, u *User) (*User, error)
	UpdatePassword(ctx context.Context, id uint, hash string, tokenVersion int) error
	Delete(ctx context.Context, id uint) error
}

// AuthClaims JWT 载荷。
type AuthClaims struct {
	UserID       uint     `json:"uid"`
	Username     string   `json:"sub"`
	DisplayName  string   `json:"name"`
	Role         string   `json:"role"`
	TokenVersion int      `json:"ver,omitempty"`
	AllowedSites []string `json:"sites,omitempty"`
	Exp          int64    `json:"exp"`
}

type claimsCtxKey struct{}

// WithClaims 将已认证的用户信息存入 Context。
func WithClaims(ctx context.Context, c *AuthClaims) context.Context {
	return context.WithValue(ctx, claimsCtxKey{}, c)
}

// ClaimsFromContext 从 Context 读取当前用户。
func ClaimsFromContext(ctx context.Context) (*AuthClaims, bool) {
	c, ok := ctx.Value(claimsCtxKey{}).(*AuthClaims)
	return c, ok && c != nil
}

// AllowedSitesFromContext 返回当前用户的站点可见范围; restricted=false 表示全站点可见。
func AllowedSitesFromContext(ctx context.Context) ([]string, bool) {
	c, ok := ClaimsFromContext(ctx)
	if !ok || c.Role == UserRoleAdmin || len(c.AllowedSites) == 0 {
		return nil, false
	}
	return c.AllowedSites, true
}

// CheckSiteAccess 校验当前用户是否有权访问目标站点(restricted 且站点不在白名单时返回 ErrForbidden)。
func CheckSiteAccess(ctx context.Context, siteName string) error {
	allowed, restricted := AllowedSitesFromContext(ctx)
	if !restricted {
		return nil
	}
	siteName = strings.TrimSpace(siteName)
	for _, s := range allowed {
		if strings.EqualFold(strings.TrimSpace(s), siteName) {
			return nil
		}
	}
	return ErrForbidden
}

// SiteAllowed 判断指定站点名称是否在用户允许列表中。
func SiteAllowed(ctx context.Context, siteName string) bool {
	return CheckSiteAccess(ctx, siteName) == nil
}

type sseTicketEntry struct {
	claims    *AuthClaims
	expiresAt time.Time
}

type loginFailBucket struct {
	count   int
	resetAt time.Time
}

// AuthUsecase 鉴权、会话吊销、OIDC SSO、操作审计与用户管理。
type AuthUsecase struct {
	repo           UserRepo
	audit          AuditRepo
	enabled        bool
	jwtSecret      []byte
	jwtTTL         time.Duration
	initUser       string
	initPass       string
	loginRateLimit int
	oidcCfg        *conf.Security_OIDC

	mu          sync.Mutex
	loginFails  map[string]*loginFailBucket
	sseTickets  map[string]sseTicketEntry
}

func NewAuthUsecase(repo UserRepo, audit AuditRepo, sec *conf.Security) (*AuthUsecase, error) {
	secret := sec.GetJwtSecret()
	if secret == "" {
		secret = sec.GetSecretKey()
	}
	if secret == "" {
		secret = "hoptrace-dev-secret-change-me"
	}
	ttl := sec.GetJwtTtl().AsDuration()
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	initUser := strings.TrimSpace(sec.GetInitAdminUser())
	if initUser == "" {
		initUser = "admin"
	}
	initPass := sec.GetInitAdminPassword()
	if initPass == "" {
		initPass = "admin123"
	}
	rateLimit := int(sec.GetLoginRateLimit())
	if rateLimit <= 0 {
		rateLimit = 10
	}
	uc := &AuthUsecase{
		repo:           repo,
		audit:          audit,
		enabled:        sec.GetAuthEnabled(),
		jwtSecret:      []byte(secret),
		jwtTTL:         ttl,
		initUser:       initUser,
		initPass:       initPass,
		loginRateLimit: rateLimit,
		oidcCfg:        sec.GetOidc(),
		loginFails:     make(map[string]*loginFailBucket),
		sseTickets:     make(map[string]sseTicketEntry),
	}
	if err := uc.ensureInitialAdmin(context.Background()); err != nil {
		return nil, err
	}
	return uc, nil
}

func (uc *AuthUsecase) Enabled() bool { return uc.enabled }

func (uc *AuthUsecase) AuditRepo() AuditRepo { return uc.audit }

func (uc *AuthUsecase) ensureInitialAdmin(ctx context.Context) error {
	n, err := uc.repo.Count(ctx)
	if err != nil || n > 0 {
		return err
	}
	hash, err := hashPassword(uc.initPass)
	if err != nil {
		return err
	}
	_, err = uc.repo.Create(ctx, &User{
		Username:     uc.initUser,
		DisplayName:  "系统管理员",
		PasswordHash: hash,
		Role:         UserRoleAdmin,
		TokenVersion: 1,
		AuthSource:   "local",
	})
	return err
}

func (uc *AuthUsecase) loginBucketKey(ctx context.Context, username string) string {
	ip := ClientIPFromContext(ctx)
	return strings.ToLower(strings.TrimSpace(username)) + "|" + ip
}

func (uc *AuthUsecase) checkLoginAllowed(ctx context.Context, username string) error {
	key := uc.loginBucketKey(ctx, username)
	now := time.Now()
	uc.mu.Lock()
	defer uc.mu.Unlock()
	for k, b := range uc.loginFails {
		if now.After(b.resetAt) {
			delete(uc.loginFails, k)
		}
	}
	if b, ok := uc.loginFails[key]; ok && now.Before(b.resetAt) && b.count >= uc.loginRateLimit {
		return ErrRateLimited
	}
	return nil
}

func (uc *AuthUsecase) recordLoginFailure(ctx context.Context, username string) {
	key := uc.loginBucketKey(ctx, username)
	now := time.Now()
	uc.mu.Lock()
	defer uc.mu.Unlock()
	b, ok := uc.loginFails[key]
	if !ok || now.After(b.resetAt) {
		uc.loginFails[key] = &loginFailBucket{count: 1, resetAt: now.Add(time.Minute)}
		return
	}
	b.count++
}

func (uc *AuthUsecase) clearLoginFailures(ctx context.Context, username string) {
	key := uc.loginBucketKey(ctx, username)
	uc.mu.Lock()
	delete(uc.loginFails, key)
	uc.mu.Unlock()
}

func (uc *AuthUsecase) Login(ctx context.Context, username, password string) (string, int64, *User, error) {
	username = strings.TrimSpace(username)
	if err := uc.checkLoginAllowed(ctx, username); err != nil {
		RecordAudit(ctx, uc.audit, "login", "auth", username, "failed", "rate limited")
		return "", 0, nil, err
	}
	u, err := uc.repo.FindByUsername(ctx, username)
	if err != nil {
		uc.recordLoginFailure(ctx, username)
		RecordAudit(ctx, uc.audit, "login", "auth", username, "failed", "user not found")
		return "", 0, nil, ErrInvalidCredentials
	}
	ok, needsRehash := verifyPassword(password, u.PasswordHash)
	if !ok {
		uc.recordLoginFailure(ctx, username)
		RecordAudit(ctx, uc.audit, "login", "auth", username, "failed", "invalid password")
		return "", 0, nil, ErrInvalidCredentials
	}
	uc.clearLoginFailures(ctx, username)
	if needsRehash {
		if newHash, hErr := hashPassword(password); hErr == nil {
			ver := u.TokenVersion
			if ver <= 0 {
				ver = 1
			}
			_ = uc.repo.UpdatePassword(ctx, u.ID, newHash, ver)
			u.PasswordHash = newHash
		}
	}
	tok, exp, err := uc.issueTokenForUser(u)
	if err != nil {
		return "", 0, nil, err
	}
	RecordAudit(WithClaims(ctx, &AuthClaims{UserID: u.ID, Username: u.Username, Role: u.Role}), uc.audit, "login", "auth", u.Username, "ok", "local password login")
	return tok, exp, u, nil
}

func (uc *AuthUsecase) issueTokenForUser(u *User) (string, int64, error) {
	exp := time.Now().Add(uc.jwtTTL).Unix()
	ver := u.TokenVersion
	if ver <= 0 {
		ver = 1
	}
	tok, err := uc.SignToken(&AuthClaims{
		UserID:       u.ID,
		Username:     u.Username,
		DisplayName:  u.DisplayName,
		Role:         u.Role,
		TokenVersion: ver,
		AllowedSites: normalizeSites(u.AllowedSites),
		Exp:          exp,
	})
	return tok, exp, err
}

func (uc *AuthUsecase) CurrentUser(ctx context.Context) (*User, bool, error) {
	if !uc.enabled {
		return &User{ID: 0, Username: "local-admin", DisplayName: "网络运维", Role: UserRoleAdmin, AuthSource: "local"}, false, nil
	}
	claims, ok := ClaimsFromContext(ctx)
	if !ok {
		return nil, true, nil
	}
	u, err := uc.repo.Get(ctx, claims.UserID)
	if err != nil {
		return nil, true, nil
	}
	return u, true, nil
}

func (uc *AuthUsecase) ChangePassword(ctx context.Context, oldPwd, newPwd string) error {
	if len(newPwd) < 6 {
		return errors.BadRequest(v1.ErrorReason_INVALID_CREDENTIALS.String(), "password must be at least 6 characters")
	}
	claims, ok := ClaimsFromContext(ctx)
	if !ok || claims.UserID == 0 {
		return ErrUnauthorized
	}
	u, err := uc.repo.Get(ctx, claims.UserID)
	if err != nil {
		return err
	}
	valid, _ := verifyPassword(oldPwd, u.PasswordHash)
	if !valid {
		return ErrInvalidCredentials
	}
	hash, err := hashPassword(newPwd)
	if err != nil {
		return err
	}
	nextVer := u.TokenVersion + 1
	if nextVer <= 1 {
		nextVer = 2
	}
	if err := uc.repo.UpdatePassword(ctx, u.ID, hash, nextVer); err != nil {
		return err
	}
	RecordAudit(ctx, uc.audit, "change_password", "user", fmt.Sprintf("%d", u.ID), "ok", "self password changed")
	return nil
}

func (uc *AuthUsecase) ResetUserPassword(ctx context.Context, id uint, newPwd string) error {
	if len(newPwd) < 6 {
		return errors.BadRequest(v1.ErrorReason_INVALID_CREDENTIALS.String(), "password must be at least 6 characters")
	}
	u, err := uc.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	hash, err := hashPassword(newPwd)
	if err != nil {
		return err
	}
	nextVer := u.TokenVersion + 1
	if nextVer <= 1 {
		nextVer = 2
	}
	if err := uc.repo.UpdatePassword(ctx, u.ID, hash, nextVer); err != nil {
		return err
	}
	RecordAudit(ctx, uc.audit, "reset_password", "user", u.Username, "ok", "admin reset user password")
	return nil
}

func (uc *AuthUsecase) ListUsers(ctx context.Context) ([]*User, error) {
	return uc.repo.List(ctx)
}

func (uc *AuthUsecase) CreateUser(ctx context.Context, username, password, displayName, role string, allowedSites []string) (*User, error) {
	username = strings.TrimSpace(username)
	if username == "" || len(password) < 6 {
		return nil, errors.BadRequest(v1.ErrorReason_INVALID_CREDENTIALS.String(), "invalid username or password too short")
	}
	role, err := normalizeUserRole(role)
	if err != nil {
		return nil, err
	}
	if _, err := uc.repo.FindByUsername(ctx, username); err == nil {
		return nil, ErrUserAlreadyExists
	}
	hash, err := hashPassword(password)
	if err != nil {
		return nil, err
	}
	if displayName == "" {
		displayName = username
	}
	created, err := uc.repo.Create(ctx, &User{
		Username:     username,
		DisplayName:  displayName,
		PasswordHash: hash,
		Role:         role,
		TokenVersion: 1,
		AllowedSites: normalizeSites(allowedSites),
		AuthSource:   "local",
	})
	if err != nil {
		return nil, err
	}
	RecordAudit(ctx, uc.audit, "create_user", "user", username, "ok", fmt.Sprintf("role=%s sites=%v", role, created.AllowedSites))
	return created, nil
}

func (uc *AuthUsecase) UpdateUser(ctx context.Context, id uint, displayName, role string, allowedSites []string, sitesSpecified bool) (*User, error) {
	u, err := uc.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if dn := strings.TrimSpace(displayName); dn != "" {
		u.DisplayName = dn
	}
	if r := strings.TrimSpace(role); r != "" {
		nr, err := normalizeUserRole(r)
		if err != nil {
			return nil, err
		}
		if claims, ok := ClaimsFromContext(ctx); ok && claims.UserID == id && nr != UserRoleAdmin {
			return nil, ErrForbidden
		}
		if u.Role != nr {
			u.Role = nr
			u.TokenVersion++
		}
	}
	if sitesSpecified {
		u.AllowedSites = normalizeSites(allowedSites)
		u.TokenVersion++
	}
	updated, err := uc.repo.Update(ctx, u)
	if err != nil {
		return nil, err
	}
	RecordAudit(ctx, uc.audit, "update_user", "user", u.Username, "ok", fmt.Sprintf("role=%s sites=%v", updated.Role, updated.AllowedSites))
	return updated, nil
}

func (uc *AuthUsecase) DeleteUser(ctx context.Context, id uint) error {
	if claims, ok := ClaimsFromContext(ctx); ok && claims.UserID == id {
		return ErrForbidden
	}
	u, _ := uc.repo.Get(ctx, id)
	if err := uc.repo.Delete(ctx, id); err != nil {
		return err
	}
	target := fmt.Sprintf("%d", id)
	if u != nil {
		target = u.Username
	}
	RecordAudit(ctx, uc.audit, "delete_user", "user", target, "ok", "deleted user account")
	return nil
}

func (uc *AuthUsecase) ListAuditLogs(ctx context.Context, f AuditFilter, page, size int) ([]*AuditLog, int64, error) {
	if uc.audit == nil {
		return nil, 0, nil
	}
	return uc.audit.List(ctx, f, page, size)
}

func normalizeUserRole(role string) (string, error) {
	switch role {
	case UserRoleAdmin, UserRoleOperator, UserRoleViewer:
		return role, nil
	case "":
		return UserRoleViewer, nil
	default:
		return "", errors.BadRequest(v1.ErrorReason_INVALID_CREDENTIALS.String(), "invalid role")
	}
}

func normalizeSites(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// ---------- HS256 JWT + TokenVersion 实时校验 ----------

func (uc *AuthUsecase) SignToken(c *AuthClaims) (string, error) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payloadBytes, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signingInput := header + "." + payload
	mac := hmac.New(sha256.New, uc.jwtSecret)
	mac.Write([]byte(signingInput))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + sig, nil
}

func (uc *AuthUsecase) ParseToken(tok string) (*AuthClaims, error) {
	return uc.ValidateToken(context.Background(), tok)
}

func (uc *AuthUsecase) ValidateToken(ctx context.Context, tok string) (*AuthClaims, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, ErrUnauthorized
	}
	signingInput := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, uc.jwtSecret)
	mac.Write([]byte(signingInput))
	expected := mac.Sum(nil)
	got, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || subtle.ConstantTimeCompare(expected, got) != 1 {
		return nil, ErrUnauthorized
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrUnauthorized
	}
	var c AuthClaims
	if err := json.Unmarshal(payloadBytes, &c); err != nil {
		return nil, ErrUnauthorized
	}
	if c.Exp > 0 && time.Now().Unix() > c.Exp {
		return nil, ErrUnauthorized
	}
	// 实时核对用户是否存在且 TokenVersion 未被吊销(支持改密/删号/改权限后立即生效)
	if uc.repo != nil && c.UserID > 0 {
		u, err := uc.repo.Get(ctx, c.UserID)
		if err != nil {
			return nil, ErrUnauthorized
		}
		dbVer := u.TokenVersion
		if dbVer <= 0 {
			dbVer = 1
		}
		tokVer := c.TokenVersion
		if tokVer <= 0 {
			tokVer = 1
		}
		if tokVer != dbVer {
			return nil, ErrUnauthorized
		}
		c.Role = u.Role
		c.DisplayName = u.DisplayName
		c.AllowedSites = normalizeSites(u.AllowedSites)
	}
	return &c, nil
}

// ---------- Bcrypt 密码哈希 + 旧版 s256$ 平滑升级 ----------

func hashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func verifyPassword(password, stored string) (bool, bool) {
	if strings.HasPrefix(stored, "$2a$") || strings.HasPrefix(stored, "$2b$") || strings.HasPrefix(stored, "$2y$") {
		return bcrypt.CompareHashAndPassword([]byte(stored), []byte(password)) == nil, false
	}
	parts := strings.Split(stored, "$")
	if len(parts) != 3 || parts[0] != "s256" {
		return false, false
	}
	salt, err1 := hex.DecodeString(parts[1])
	want, err2 := hex.DecodeString(parts[2])
	if err1 != nil || err2 != nil {
		return false, false
	}
	got := deriveLegacyKey([]byte(password), salt)
	if subtle.ConstantTimeCompare(want, got) == 1 {
		return true, true
	}
	return false, false
}

func deriveLegacyKey(password, salt []byte) []byte {
	cur := make([]byte, 0, len(salt)+len(password))
	cur = append(cur, salt...)
	cur = append(cur, password...)
	sum := sha256.Sum256(cur)
	for i := 0; i < 10000; i++ {
		h := sha256.New()
		h.Write(sum[:])
		h.Write(salt)
		h.Sum(sum[:0])
	}
	out := make([]byte, len(sum))
	copy(out, sum[:])
	return out
}
