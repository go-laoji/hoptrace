package biz

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

// AuditLog 操作审计记录 DO。
type AuditLog struct {
	ID        uint
	Username  string
	Role      string
	Action    string
	Resource  string
	TargetID  string
	Detail    string
	ClientIP  string
	Status    string // ok / failed
	CreatedAt time.Time
}

type AuditFilter struct {
	Username string
	Action   string
	Resource string
	Keyword  string
}

type AuditRepo interface {
	Create(ctx context.Context, entry *AuditLog) error
	List(ctx context.Context, f AuditFilter, page, size int) ([]*AuditLog, int64, error)
}

type clientIPCtxKey struct{}

func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPCtxKey{}, ip)
}

func ClientIPFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(clientIPCtxKey{}).(string); ok {
		return v
	}
	return ""
}

// RecordAudit 统一写入操作审计日志(容忍 repo 为 nil 以便单测轻量构造)。
func RecordAudit(ctx context.Context, repo AuditRepo, action, resource, targetID, status, detail string) {
	if repo == nil {
		return
	}
	username := "system"
	role := ""
	if c, ok := ClaimsFromContext(ctx); ok && c.Username != "" {
		username = c.Username
		role = c.Role
	}
	if status == "" {
		status = "ok"
	}
	_ = repo.Create(ctx, &AuditLog{
		Username:  username,
		Role:      role,
		Action:    action,
		Resource:  resource,
		TargetID:  targetID,
		Detail:    detail,
		ClientIP:  ClientIPFromContext(ctx),
		Status:    status,
		CreatedAt: time.Now(),
	})
}

// ValidateWebhookURL 校验外部回调地址,拦截回环地址、云元数据地址(169.254.169.254)及可选私网 SSRF。
func ValidateWebhookURL(raw string, blockPrivate bool) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return fmt.Errorf("webhook URL must be valid http/https URL")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || host == "metadata.google.internal" {
		return fmt.Errorf("webhook target host %q is blocked by SSRF policy", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedWebhookIP(ip, blockPrivate) {
			return fmt.Errorf("webhook target IP %q is blocked by SSRF policy", ip.String())
		}
		return nil
	}
	// 若是域名且能解析出危险地址也予以拦截;离线无法解析则放行标准公网域名(如 oapi.dingtalk.com)
	ips, err := net.LookupIP(host)
	if err == nil {
		for _, ip := range ips {
			if isBlockedWebhookIP(ip, blockPrivate) {
				return fmt.Errorf("webhook host %q resolves to blocked IP %q", host, ip.String())
			}
		}
	}
	return nil
}

func isBlockedWebhookIP(ip net.IP, blockPrivate bool) bool {
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 169 && v4[1] == 254 {
		return true
	}
	if blockPrivate && ip.IsPrivate() {
		return true
	}
	return false
}
