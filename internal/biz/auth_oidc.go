package biz

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// OIDCConfigInfo 前端获取的 SSO 配置。
type OIDCConfigInfo struct {
	Enabled      bool
	ProviderName string
	AuthorizeURL string
	State        string
	MockMode     bool
}

// IssueSSETicket 签发 60s 一次性 SSE 连接票据,避免在 URL Query 暴露长效 JWT。
func (uc *AuthUsecase) IssueSSETicket(ctx context.Context) (string, int64, error) {
	var claims *AuthClaims
	if !uc.enabled {
		claims = &AuthClaims{Username: "local-admin", DisplayName: "网络运维", Role: UserRoleAdmin}
	} else {
		c, ok := ClaimsFromContext(ctx)
		if !ok || c == nil {
			return "", 0, ErrUnauthorized
		}
		claims = c
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", 0, err
	}
	ticket := hex.EncodeToString(raw)
	exp := time.Now().Add(60 * time.Second)

	uc.mu.Lock()
	now := time.Now()
	for k, v := range uc.sseTickets {
		if now.After(v.expiresAt) {
			delete(uc.sseTickets, k)
		}
	}
	uc.sseTickets[ticket] = sseTicketEntry{claims: claims, expiresAt: exp}
	uc.mu.Unlock()
	return ticket, exp.Unix(), nil
}

// ConsumeSSETicket 消费一次性 SSE 票据。
func (uc *AuthUsecase) ConsumeSSETicket(ticket string) (*AuthClaims, error) {
	ticket = strings.TrimSpace(ticket)
	if ticket == "" {
		return nil, ErrUnauthorized
	}
	uc.mu.Lock()
	entry, ok := uc.sseTickets[ticket]
	if ok {
		delete(uc.sseTickets, ticket)
	}
	uc.mu.Unlock()
	if !ok || time.Now().After(entry.expiresAt) {
		return nil, ErrUnauthorized
	}
	return entry.claims, nil
}

// GetOIDCConfig 返回 OIDC 登录引导信息与防 CSRF State。
func (uc *AuthUsecase) GetOIDCConfig(ctx context.Context) (*OIDCConfigInfo, error) {
	cfg := uc.oidcCfg
	if cfg == nil || !cfg.GetEnabled() {
		return &OIDCConfigInfo{Enabled: false}, nil
	}
	provider := strings.TrimSpace(cfg.GetProviderName())
	if provider == "" {
		provider = "企业统一身份认证 (SSO)"
	}
	state, err := uc.signOIDCState()
	if err != nil {
		return nil, err
	}
	if cfg.GetMockMode() {
		return &OIDCConfigInfo{
			Enabled:      true,
			ProviderName: provider,
			AuthorizeURL: "",
			State:        state,
			MockMode:     true,
		}, nil
	}

	authURL := strings.TrimSpace(cfg.GetAuthUrl())
	if authURL == "" && strings.TrimSpace(cfg.GetIssuerUrl()) != "" {
		if disc, err := uc.discoverOIDCEndpoints(ctx, cfg.GetIssuerUrl()); err == nil {
			authURL = disc.AuthEndpoint
		}
	}
	if authURL == "" {
		return &OIDCConfigInfo{Enabled: false}, nil
	}
	scopes := cfg.GetScopes()
	if len(scopes) == 0 {
		scopes = []string{"openid", "profile", "email"}
	}
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", cfg.GetClientId())
	q.Set("redirect_uri", cfg.GetRedirectUrl())
	q.Set("scope", strings.Join(scopes, " "))
	q.Set("state", state)
	sep := "?"
	if strings.Contains(authURL, "?") {
		sep = "&"
	}
	return &OIDCConfigInfo{
		Enabled:      true,
		ProviderName: provider,
		AuthorizeURL: authURL + sep + q.Encode(),
		State:        state,
		MockMode:     false,
	}, nil
}

// OIDCCallback 处理 OIDC 授权码回调并自动签发本地会话令牌。
func (uc *AuthUsecase) OIDCCallback(ctx context.Context, code, state, mockUser, mockDisplay string) (string, int64, *User, error) {
	cfg := uc.oidcCfg
	if cfg == nil || !cfg.GetEnabled() {
		return "", 0, nil, ErrOIDCDisabled
	}
	if err := uc.verifyOIDCState(state); err != nil {
		return "", 0, nil, ErrOIDCExchangeFailed
	}

	var username, displayName string
	if cfg.GetMockMode() {
		username = strings.TrimSpace(mockUser)
		if username == "" {
			username = strings.TrimSpace(code)
		}
		if username == "" {
			username = "sso-operator"
		}
		displayName = strings.TrimSpace(mockDisplay)
		if displayName == "" {
			displayName = username + " (SSO)"
		}
	} else {
		if strings.TrimSpace(code) == "" {
			return "", 0, nil, ErrOIDCExchangeFailed
		}
		sub, name, err := uc.exchangeOIDCCode(ctx, code)
		if err != nil {
			RecordAudit(ctx, uc.audit, "oidc_login", "auth", "", "failed", err.Error())
			return "", 0, nil, ErrOIDCExchangeFailed
		}
		username = sub
		displayName = name
	}

	u, err := uc.repo.FindByUsername(ctx, username)
	if err != nil {
		defRole, rErr := normalizeUserRole(cfg.GetDefaultRole())
		if rErr != nil {
			defRole = UserRoleViewer
		}
		randBytes := make([]byte, 16)
		_, _ = rand.Read(randBytes)
		hash, hErr := hashPassword(hex.EncodeToString(randBytes))
		if hErr != nil {
			return "", 0, nil, hErr
		}
		if displayName == "" {
			displayName = username
		}
		u, err = uc.repo.Create(ctx, &User{
			Username:     username,
			DisplayName:  displayName,
			PasswordHash: hash,
			Role:         defRole,
			TokenVersion: 1,
			AuthSource:   "oidc",
		})
		if err != nil {
			return "", 0, nil, err
		}
	}

	tok, exp, err := uc.issueTokenForUser(u)
	if err != nil {
		return "", 0, nil, err
	}
	RecordAudit(WithClaims(ctx, &AuthClaims{UserID: u.ID, Username: u.Username, Role: u.Role}), uc.audit, "oidc_login", "auth", u.Username, "ok", "OIDC SSO login")
	return tok, exp, u, nil
}

func (uc *AuthUsecase) signOIDCState() (string, error) {
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	exp := time.Now().Add(10 * time.Minute).Unix()
	body := fmt.Sprintf("%d.%s", exp, hex.EncodeToString(nonce))
	mac := hmac.New(sha256.New, uc.jwtSecret)
	mac.Write([]byte(body))
	sig := hex.EncodeToString(mac.Sum(nil))
	return body + "." + sig, nil
}

func (uc *AuthUsecase) verifyOIDCState(state string) error {
	parts := strings.Split(strings.TrimSpace(state), ".")
	if len(parts) != 3 {
		return ErrOIDCExchangeFailed
	}
	exp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return ErrOIDCExchangeFailed
	}
	body := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, uc.jwtSecret)
	mac.Write([]byte(body))
	want := mac.Sum(nil)
	got, err := hex.DecodeString(parts[2])
	if err != nil || subtle.ConstantTimeCompare(want, got) != 1 {
		return ErrOIDCExchangeFailed
	}
	return nil
}

type oidcDiscoveryDoc struct {
	AuthEndpoint     string `json:"authorization_endpoint"`
	TokenEndpoint    string `json:"token_endpoint"`
	UserinfoEndpoint string `json:"userinfo_endpoint"`
}

func (uc *AuthUsecase) discoverOIDCEndpoints(ctx context.Context, issuer string) (*oidcDiscoveryDoc, error) {
	wellKnown := strings.TrimRight(strings.TrimSpace(issuer), "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, wellKnown, nil)
	if err != nil {
		return nil, err
	}
	cli := &http.Client{Timeout: 8 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("discovery status %d", resp.StatusCode)
	}
	var doc oidcDiscoveryDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&doc); err != nil {
		return nil, err
	}
	return &doc, nil
}

func (uc *AuthUsecase) exchangeOIDCCode(ctx context.Context, code string) (string, string, error) {
	cfg := uc.oidcCfg
	tokenURL := strings.TrimSpace(cfg.GetTokenUrl())
	userinfoURL := strings.TrimSpace(cfg.GetUserinfoUrl())
	if (tokenURL == "" || userinfoURL == "") && strings.TrimSpace(cfg.GetIssuerUrl()) != "" {
		if disc, err := uc.discoverOIDCEndpoints(ctx, cfg.GetIssuerUrl()); err == nil {
			if tokenURL == "" {
				tokenURL = disc.TokenEndpoint
			}
			if userinfoURL == "" {
				userinfoURL = disc.UserinfoEndpoint
			}
		}
	}
	if tokenURL == "" {
		return "", "", fmt.Errorf("missing token endpoint")
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("client_id", cfg.GetClientId())
	form.Set("client_secret", cfg.GetClientSecret())
	form.Set("redirect_uri", cfg.GetRedirectUrl())

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	cli := &http.Client{Timeout: 10 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", "", fmt.Errorf("token exchange HTTP %d", resp.StatusCode)
	}
	var tokResp struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 128*1024)).Decode(&tokResp); err != nil {
		return "", "", err
	}

	claims := map[string]any{}
	if tokResp.IDToken != "" {
		if parts := strings.Split(tokResp.IDToken, "."); len(parts) == 3 {
			if b, err := base64.RawURLEncoding.DecodeString(parts[1]); err == nil {
				_ = json.Unmarshal(b, &claims)
			}
		}
	}
	if userinfoURL != "" && tokResp.AccessToken != "" {
		uReq, err := http.NewRequestWithContext(ctx, http.MethodGet, userinfoURL, nil)
		if err == nil {
			uReq.Header.Set("Authorization", "Bearer "+tokResp.AccessToken)
			if uResp, err := cli.Do(uReq); err == nil {
				if uResp.StatusCode < 400 {
					_ = json.NewDecoder(io.LimitReader(uResp.Body, 64*1024)).Decode(&claims)
				}
				_ = uResp.Body.Close()
			}
		}
	}

	username := firstClaimString(claims, "preferred_username", "email", "upn", "sub")
	if username == "" {
		return "", "", fmt.Errorf("missing username claim in OIDC response")
	}
	displayName := firstClaimString(claims, "name", "nickname", "preferred_username")
	return username, displayName, nil
}

func firstClaimString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}
