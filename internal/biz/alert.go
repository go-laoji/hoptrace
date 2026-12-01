package biz

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// 告警类型
const (
	AlertDeviceOffline    = "device_offline"
	AlertLinkDown         = "link_down"
	AlertNewEndpoint      = "new_endpoint"
	AlertEndpointMoved    = "endpoint_moved"
	AlertIPConflict       = "ip_conflict"
	AlertSuspectHub       = "suspect_hub"
	AlertSyslogSecurity   = "syslog_security"
	AlertOpticalLowPower  = "optical_low_power"
	AlertBindingViolation = "binding_violation"
)

// 告警级别与状态
const (
	SeverityCritical = "critical"
	SeverityWarning  = "warning"
	SeverityInfo     = "info"

	AlertOpen     = "open"
	AlertAcked    = "acked"
	AlertResolved = "resolved"
)

// Alert 告警记录 DO。
type Alert struct {
	ID           uint
	Kind         string
	Severity     string
	Title        string
	Message      string
	TargetKey    string
	DeviceID     uint
	EndpointID   uint
	Site         string
	Status       string
	AckedBy      string
	Suppressed   bool
	SuppressedBy string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	ResolvedAt   *time.Time
}

// AlertChannel 告警通知渠道(企业微信/钉钉/飞书/通用 Webhook/SMTP 邮件)。
type AlertChannel struct {
	ID           uint
	Name         string
	Kind         string // wecom / dingtalk / feishu / webhook / smtp
	WebhookURL   string
	Secret       string
	Enabled      bool
	Kinds        []string
	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string
	SMTPTo       string
	CreatedAt    time.Time
}

// MaintenanceWindow 变更割接静默维护窗口 DO。
type MaintenanceWindow struct {
	ID        uint
	Name      string
	Site      string
	DeviceIDs []uint
	StartsAt  time.Time
	EndsAt    time.Time
	Reason    string
	CreatedBy string
	Active    bool
	CreatedAt time.Time
}

// SyslogEntry 设备 Syslog 日志 DO。
type SyslogEntry struct {
	ID         uint
	SourceIP   string
	DeviceID   uint
	DeviceName string
	Severity   int
	Facility   string
	Tag        string
	Message    string
	ReceivedAt time.Time
}

type AlertFilter struct {
	Status            string
	Severity          string
	Kind              string
	Site              string
	IncludeSuppressed bool
	AllowedSites      []string
}

type SyslogFilter struct {
	Keyword     string
	SourceIP    string
	MaxSeverity int
}

type AlertRepo interface {
	ListAlerts(ctx context.Context, f AlertFilter, page, size int) ([]*Alert, int64, error)
	GetAlert(ctx context.Context, id uint) (*Alert, error)
	FindOpenByKey(ctx context.Context, kind, targetKey string) (*Alert, error)
	ListOpenByKind(ctx context.Context, kind string) ([]*Alert, error)
	CreateAlert(ctx context.Context, a *Alert) (*Alert, error)
	UpdateAlert(ctx context.Context, a *Alert) error
	ListChannels(ctx context.Context) ([]*AlertChannel, error)
	GetChannel(ctx context.Context, id uint) (*AlertChannel, error)
	SaveChannel(ctx context.Context, c *AlertChannel) (*AlertChannel, error)
	DeleteChannel(ctx context.Context, id uint) error
	CreateSyslog(ctx context.Context, e *SyslogEntry) error
	CreateSyslogBatch(ctx context.Context, entries []*SyslogEntry) error
	ListSyslogs(ctx context.Context, f SyslogFilter, page, size int) ([]*SyslogEntry, int64, error)
	ListMaintenanceWindows(ctx context.Context) ([]*MaintenanceWindow, error)
	SaveMaintenanceWindow(ctx context.Context, w *MaintenanceWindow) (*MaintenanceWindow, error)
	DeleteMaintenanceWindow(ctx context.Context, id uint) error
}

// AlertNotifier 发送告警到外部通知渠道(企业微信/钉钉/飞书/通用 JSON/SMTP 邮件)。
type AlertNotifier interface {
	Send(ctx context.Context, ch *AlertChannel, a *Alert) (string, error)
}

// AlertUsecase 告警触发、去重、自动恢复、维护窗口静默、拓扑根因抑制与多渠道推送编排。
type AlertUsecase struct {
	repo             AlertRepo
	notifier         AlertNotifier
	bus              *EventBus
	devices          DeviceRepo
	topo             TopologyRepo
	BlockPrivateHook bool
}

func NewAlertUsecase(repo AlertRepo, notifier AlertNotifier, bus *EventBus) *AlertUsecase {
	return &AlertUsecase{repo: repo, notifier: notifier, bus: bus}
}

func (uc *AlertUsecase) SetTopologyContext(devices DeviceRepo, topo TopologyRepo) {
	uc.devices = devices
	uc.topo = topo
}

func (uc *AlertUsecase) ListAlerts(ctx context.Context, f AlertFilter, page, size int) ([]*Alert, int64, error) {
	if allowed, restricted := AllowedSitesFromContext(ctx); restricted {
		if f.Site != "" && !SiteAllowed(ctx, f.Site) {
			return []*Alert{}, 0, nil
		}
		f.AllowedSites = allowed
	}
	return uc.repo.ListAlerts(ctx, f, page, size)
}

func (uc *AlertUsecase) Ack(ctx context.Context, id uint) (*Alert, error) {
	a, err := uc.repo.GetAlert(ctx, id)
	if err != nil {
		return nil, err
	}
	who := "admin"
	if c, ok := ClaimsFromContext(ctx); ok && c.Username != "" {
		who = c.Username
	}
	a.Status = AlertAcked
	a.AckedBy = who
	a.UpdatedAt = time.Now()
	if err := uc.repo.UpdateAlert(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

func (uc *AlertUsecase) Resolve(ctx context.Context, id uint) (*Alert, error) {
	a, err := uc.repo.GetAlert(ctx, id)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	a.Status = AlertResolved
	a.UpdatedAt = now
	a.ResolvedAt = &now
	if err := uc.repo.UpdateAlert(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

// AutoResolve 故障消除时自动关闭对应未恢复告警。
func (uc *AlertUsecase) AutoResolve(ctx context.Context, kind, targetKey, note string) {
	if uc == nil || uc.repo == nil || targetKey == "" {
		return
	}
	old, err := uc.repo.FindOpenByKey(ctx, kind, targetKey)
	if err != nil || old == nil {
		return
	}
	now := time.Now()
	old.Status = AlertResolved
	old.UpdatedAt = now
	old.ResolvedAt = &now
	if note != "" {
		old.Message = old.Message + " | [自动恢复] " + note
	}
	if err := uc.repo.UpdateAlert(ctx, old); err == nil && uc.bus != nil {
		uc.bus.Publish(LiveEvent{Type: "topology_updated", Source: "alert_resolved", Message: "告警已自动恢复: " + old.Title})
	}
}

// SyncKindAutoResolve 将某类告警中不再处于 activeKeys 的历史未恢复告警批量自动关闭。
func (uc *AlertUsecase) SyncKindAutoResolve(ctx context.Context, kind string, activeKeys map[string]bool, note string) {
	if uc == nil || uc.repo == nil {
		return
	}
	openAlerts, err := uc.repo.ListOpenByKind(ctx, kind)
	if err != nil {
		return
	}
	now := time.Now()
	for _, a := range openAlerts {
		if activeKeys[a.TargetKey] {
			continue
		}
		a.Status = AlertResolved
		a.UpdatedAt = now
		a.ResolvedAt = &now
		if note != "" {
			a.Message = a.Message + " | [自动恢复] " + note
		}
		_ = uc.repo.UpdateAlert(ctx, a)
	}
}

// Raise 触发告警(支持去重、维护窗口静默、拓扑上游根因抑制与异步多渠道推送)。
func (uc *AlertUsecase) Raise(ctx context.Context, a *Alert) {
	if uc == nil || uc.repo == nil {
		return
	}
	if a.Site == "" && a.DeviceID > 0 && uc.devices != nil {
		if d, err := uc.devices.Get(ctx, a.DeviceID); err == nil && d != nil {
			a.Site = d.Site
		}
	}
	if a.TargetKey != "" {
		if old, err := uc.repo.FindOpenByKey(ctx, a.Kind, a.TargetKey); err == nil && old != nil {
			old.Message = a.Message
			old.UpdatedAt = time.Now()
			_ = uc.repo.UpdateAlert(ctx, old)
			return
		}
	}

	now := time.Now()
	// 1. 维护静默窗口校验
	if winName := uc.matchMaintenanceWindow(ctx, a.Site, a.DeviceID, now); winName != "" {
		a.Suppressed = true
		a.SuppressedBy = "maintenance:" + winName
	}
	// 2. 拓扑根因收敛: 上游核心/汇聚/防火墙已离线时抑制下游接入设备离线风暴
	if !a.Suppressed && a.Kind == AlertDeviceOffline && a.DeviceID > 0 {
		if rootName := uc.findOfflineUpstreamRootCause(ctx, a.DeviceID); rootName != "" {
			a.Suppressed = true
			a.SuppressedBy = "root_cause:" + rootName
		}
	}

	a.Status = AlertOpen
	a.CreatedAt = now
	a.UpdatedAt = now
	created, err := uc.repo.CreateAlert(ctx, a)
	if err != nil {
		return
	}
	if !created.Suppressed {
		if uc.bus != nil {
			uc.bus.Publish(LiveEvent{Type: "topology_updated", Source: "alert", Message: "新告警: " + created.Title})
		}
		go uc.dispatch(created)
	}
}

func (uc *AlertUsecase) matchMaintenanceWindow(ctx context.Context, site string, deviceID uint, now time.Time) string {
	wins, err := uc.repo.ListMaintenanceWindows(ctx)
	if err != nil {
		return ""
	}
	for _, w := range wins {
		if now.Before(w.StartsAt) || now.After(w.EndsAt) {
			continue
		}
		if len(w.DeviceIDs) > 0 {
			for _, id := range w.DeviceIDs {
				if id == deviceID && deviceID > 0 {
					return w.Name
				}
			}
			continue
		}
		if strings.TrimSpace(w.Site) == "" || (site != "" && strings.EqualFold(strings.TrimSpace(w.Site), strings.TrimSpace(site))) {
			return w.Name
		}
	}
	return ""
}

func (uc *AlertUsecase) findOfflineUpstreamRootCause(ctx context.Context, deviceID uint) string {
	if uc.devices == nil || uc.topo == nil {
		return ""
	}
	dev, err := uc.devices.Get(ctx, deviceID)
	if err != nil || dev == nil {
		return ""
	}
	// 核心与防火墙本身是根因节点,不被抑制
	if dev.Role == RoleCore || dev.Role == RoleFirewall {
		return ""
	}
	links, err := uc.topo.ListLinks(ctx)
	if err != nil {
		return ""
	}
	devs, err := uc.devices.ListAll(ctx)
	if err != nil {
		return ""
	}
	devByID := make(map[uint]*Device, len(devs))
	for _, d := range devs {
		devByID[d.ID] = d
	}
	roleRank := func(r string) int {
		switch r {
		case RoleFirewall:
			return 4
		case RoleCore:
			return 3
		case RoleAggregation, RoleRouter:
			return 2
		default:
			return 1
		}
	}
	myRank := roleRank(dev.Role)
	for _, l := range links {
		var peerID uint
		if l.ADeviceID == deviceID {
			peerID = l.BDeviceID
		} else if l.BDeviceID == deviceID {
			peerID = l.ADeviceID
		} else {
			continue
		}
		peer := devByID[peerID]
		if peer != nil && roleRank(peer.Role) > myRank && peer.Status == StatusOffline {
			return firstNonEmpty(peer.Name, peer.MgmtIP)
		}
	}
	return ""
}

func (uc *AlertUsecase) dispatch(a *Alert) {
	if uc.notifier == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	chs, err := uc.repo.ListChannels(ctx)
	if err != nil {
		return
	}
	for _, ch := range chs {
		if !ch.Enabled {
			continue
		}
		if ch.Kind != "smtp" && strings.TrimSpace(ch.WebhookURL) == "" {
			continue
		}
		if len(ch.Kinds) > 0 && !containsStr(ch.Kinds, a.Kind) {
			continue
		}
		_, _ = uc.notifier.Send(ctx, ch, a)
	}
}

func (uc *AlertUsecase) ListChannels(ctx context.Context) ([]*AlertChannel, error) {
	return uc.repo.ListChannels(ctx)
}

func (uc *AlertUsecase) SaveChannel(ctx context.Context, c *AlertChannel) (*AlertChannel, error) {
	c.Name = strings.TrimSpace(c.Name)
	c.Kind = strings.ToLower(strings.TrimSpace(c.Kind))
	c.WebhookURL = strings.TrimSpace(c.WebhookURL)
	if c.Kind == "" {
		c.Kind = "webhook"
	}
	if c.Name == "" {
		return nil, ErrControlInvalidState
	}
	if c.Kind == "smtp" {
		if strings.TrimSpace(c.SMTPHost) == "" || strings.TrimSpace(c.SMTPTo) == "" {
			return nil, ErrControlInvalidState
		}
		if c.SMTPPort <= 0 {
			c.SMTPPort = 587
		}
	} else {
		if c.WebhookURL == "" {
			return nil, ErrControlInvalidState
		}
		if err := ValidateWebhookURL(c.WebhookURL, uc.BlockPrivateHook); err != nil {
			return nil, fmt.Errorf("invalid webhook URL: %w", err)
		}
	}
	if c.ID != 0 {
		if old, err := uc.repo.GetChannel(ctx, c.ID); err == nil && old != nil {
			if c.Secret == "" {
				c.Secret = old.Secret
			}
			if c.SMTPPassword == "" {
				c.SMTPPassword = old.SMTPPassword
			}
			c.CreatedAt = old.CreatedAt
		}
	}
	return uc.repo.SaveChannel(ctx, c)
}

func (uc *AlertUsecase) DeleteChannel(ctx context.Context, id uint) error {
	return uc.repo.DeleteChannel(ctx, id)
}

func (uc *AlertUsecase) TestChannel(ctx context.Context, id uint) (bool, string, error) {
	ch, err := uc.repo.GetChannel(ctx, id)
	if err != nil {
		return false, "", err
	}
	detail, err := uc.notifier.Send(ctx, ch, &Alert{
		Kind:      "test",
		Severity:  SeverityInfo,
		Title:     "HopTrace 测试告警通知",
		Message:   "这是一条来自 HopTrace 的测试推送，收到说明通知渠道配置成功。",
		CreatedAt: time.Now(),
	})
	if err != nil {
		return false, err.Error(), nil
	}
	return true, detail, nil
}

func (uc *AlertUsecase) ListMaintenanceWindows(ctx context.Context) ([]*MaintenanceWindow, error) {
	items, err := uc.repo.ListMaintenanceWindows(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for _, w := range items {
		w.Active = !now.Before(w.StartsAt) && !now.After(w.EndsAt)
	}
	return items, nil
}

func (uc *AlertUsecase) SaveMaintenanceWindow(ctx context.Context, w *MaintenanceWindow) (*MaintenanceWindow, error) {
	w.Name = strings.TrimSpace(w.Name)
	w.Site = strings.TrimSpace(w.Site)
	w.Reason = strings.TrimSpace(w.Reason)
	if w.Name == "" || w.StartsAt.IsZero() || w.EndsAt.IsZero() || !w.EndsAt.After(w.StartsAt) {
		return nil, ErrControlInvalidState
	}
	if c, ok := ClaimsFromContext(ctx); ok && c.Username != "" {
		w.CreatedBy = c.Username
	}
	saved, err := uc.repo.SaveMaintenanceWindow(ctx, w)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	saved.Active = !now.Before(saved.StartsAt) && !now.After(saved.EndsAt)
	return saved, nil
}

func (uc *AlertUsecase) DeleteMaintenanceWindow(ctx context.Context, id uint) error {
	return uc.repo.DeleteMaintenanceWindow(ctx, id)
}

func (uc *AlertUsecase) RecordSyslog(ctx context.Context, e *SyslogEntry) error {
	if err := uc.repo.CreateSyslog(ctx, e); err != nil {
		return err
	}
	uc.evaluateSyslogAlert(ctx, e)
	return nil
}

func (uc *AlertUsecase) RecordSyslogBatch(ctx context.Context, entries []*SyslogEntry) error {
	if len(entries) == 0 {
		return nil
	}
	if err := uc.repo.CreateSyslogBatch(ctx, entries); err != nil {
		return err
	}
	for _, e := range entries {
		uc.evaluateSyslogAlert(ctx, e)
	}
	return nil
}

func (uc *AlertUsecase) evaluateSyslogAlert(ctx context.Context, e *SyslogEntry) {
	upper := strings.ToUpper(e.Message)
	if e.Severity <= 3 || strings.Contains(upper, "MACFLAP") || strings.Contains(upper, "LOOPBACK") ||
		strings.Contains(upper, "PORTSEC") || strings.Contains(upper, "LOGIN_FAILED") ||
		strings.Contains(upper, "ERRDISABLE") {
		uc.Raise(ctx, &Alert{
			Kind:      AlertSyslogSecurity,
			Severity:  SeverityWarning,
			Title:     "设备安全/异常 Syslog: " + firstNonEmpty(e.DeviceName, e.SourceIP),
			Message:   e.Message,
			TargetKey: e.SourceIP + ":" + e.Tag,
			DeviceID:  e.DeviceID,
		})
	}
}

func (uc *AlertUsecase) ListSyslogs(ctx context.Context, f SyslogFilter, page, size int) ([]*SyslogEntry, int64, error) {
	return uc.repo.ListSyslogs(ctx, f, page, size)
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
