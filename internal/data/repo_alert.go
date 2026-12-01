package data

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"

	"hoptrace/internal/biz"

	"gorm.io/gorm"
)

type AlertPO struct {
	ID           uint   `gorm:"primaryKey"`
	Kind         string `gorm:"size:40;index"`
	Severity     string `gorm:"size:20;index"`
	Title        string `gorm:"size:300"`
	Message      string `gorm:"type:text"`
	TargetKey    string `gorm:"size:200;index"`
	DeviceID     uint   `gorm:"index"`
	EndpointID   uint   `gorm:"index"`
	Site         string `gorm:"size:100;index"`
	Status       string `gorm:"size:20;index"`
	AckedBy      string `gorm:"size:100"`
	Suppressed   bool   `gorm:"index"`
	SuppressedBy string `gorm:"size:200"`
	CreatedAt    time.Time `gorm:"index"`
	UpdatedAt    time.Time
	ResolvedAt   *time.Time
}

func (AlertPO) TableName() string { return "alerts" }

type AlertChannelPO struct {
	ID           uint       `gorm:"primaryKey"`
	Name         string     `gorm:"size:100;uniqueIndex"`
	Kind         string     `gorm:"size:20"`
	WebhookURL   string     `gorm:"size:500"`
	Secret       string     `gorm:"size:512"`
	Enabled      bool
	Kinds        StringList `gorm:"type:text"`
	SMTPHost     string     `gorm:"size:200"`
	SMTPPort     int
	SMTPUser     string `gorm:"size:200"`
	SMTPPassword string `gorm:"size:512"`
	SMTPFrom     string `gorm:"size:200"`
	SMTPTo       string `gorm:"size:500"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (AlertChannelPO) TableName() string { return "alert_channels" }

type MaintenanceWindowPO struct {
	ID        uint       `gorm:"primaryKey"`
	Name      string     `gorm:"size:120"`
	Site      string     `gorm:"size:100;index"`
	DeviceIDs StringList `gorm:"type:text"`
	StartsAt  time.Time  `gorm:"index"`
	EndsAt    time.Time  `gorm:"index"`
	Reason    string     `gorm:"size:500"`
	CreatedBy string     `gorm:"size:100"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (MaintenanceWindowPO) TableName() string { return "maintenance_windows" }

type SyslogPO struct {
	ID         uint      `gorm:"primaryKey"`
	SourceIP   string    `gorm:"size:64;index"`
	DeviceID   uint      `gorm:"index"`
	DeviceName string    `gorm:"size:200"`
	Severity   int       `gorm:"index"`
	Facility   string    `gorm:"size:40"`
	Tag        string    `gorm:"size:100"`
	Message    string    `gorm:"type:text"`
	ReceivedAt time.Time `gorm:"index"`
}

func (SyslogPO) TableName() string { return "syslogs" }

type alertRepo struct{ data *Data }

func NewAlertRepo(d *Data) biz.AlertRepo { return &alertRepo{data: d} }

func alertToBiz(p *AlertPO) *biz.Alert {
	return &biz.Alert{
		ID: p.ID, Kind: p.Kind, Severity: p.Severity, Title: p.Title, Message: p.Message,
		TargetKey: p.TargetKey, DeviceID: p.DeviceID, EndpointID: p.EndpointID, Site: p.Site,
		Status: p.Status, AckedBy: p.AckedBy, Suppressed: p.Suppressed, SuppressedBy: p.SuppressedBy,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, ResolvedAt: p.ResolvedAt,
	}
}

func (r *alertRepo) ListAlerts(ctx context.Context, f biz.AlertFilter, page, size int) ([]*biz.Alert, int64, error) {
	q := r.data.db.WithContext(ctx).Model(&AlertPO{})
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Severity != "" {
		q = q.Where("severity = ?", f.Severity)
	}
	if f.Kind != "" {
		q = q.Where("kind = ?", f.Kind)
	}
	if f.Site != "" {
		q = q.Where("site = ?", f.Site)
	}
	if len(f.AllowedSites) > 0 {
		q = q.Where("site IN ? OR site = ''", f.AllowedSites)
	}
	if !f.IncludeSuppressed {
		q = q.Where("suppressed = ?", false)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 200 {
		size = 50
	}
	var pos []AlertPO
	if err := q.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&pos).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*biz.Alert, 0, len(pos))
	for i := range pos {
		out = append(out, alertToBiz(&pos[i]))
	}
	return out, total, nil
}

func (r *alertRepo) GetAlert(ctx context.Context, id uint) (*biz.Alert, error) {
	var po AlertPO
	err := r.data.db.WithContext(ctx).First(&po, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrControlNotFound
	}
	if err != nil {
		return nil, err
	}
	return alertToBiz(&po), nil
}

func (r *alertRepo) FindOpenByKey(ctx context.Context, kind, targetKey string) (*biz.Alert, error) {
	var po AlertPO
	err := r.data.db.WithContext(ctx).
		Where("kind = ? AND target_key = ? AND status IN ?", kind, targetKey, []string{biz.AlertOpen, biz.AlertAcked}).
		Order("id desc").First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return alertToBiz(&po), nil
}

func (r *alertRepo) ListOpenByKind(ctx context.Context, kind string) ([]*biz.Alert, error) {
	var pos []AlertPO
	if err := r.data.db.WithContext(ctx).
		Where("kind = ? AND status IN ?", kind, []string{biz.AlertOpen, biz.AlertAcked}).
		Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.Alert, 0, len(pos))
	for i := range pos {
		out = append(out, alertToBiz(&pos[i]))
	}
	return out, nil
}

func (r *alertRepo) CreateAlert(ctx context.Context, a *biz.Alert) (*biz.Alert, error) {
	po := &AlertPO{
		Kind: a.Kind, Severity: a.Severity, Title: a.Title, Message: a.Message,
		TargetKey: a.TargetKey, DeviceID: a.DeviceID, EndpointID: a.EndpointID, Site: a.Site,
		Status: a.Status, AckedBy: a.AckedBy, Suppressed: a.Suppressed, SuppressedBy: a.SuppressedBy,
		CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt, ResolvedAt: a.ResolvedAt,
	}
	if err := r.data.db.WithContext(ctx).Create(po).Error; err != nil {
		return nil, err
	}
	return alertToBiz(po), nil
}

func (r *alertRepo) UpdateAlert(ctx context.Context, a *biz.Alert) error {
	return r.data.db.WithContext(ctx).Model(&AlertPO{}).Where("id = ?", a.ID).Updates(map[string]any{
		"status":        a.Status,
		"acked_by":      a.AckedBy,
		"message":       a.Message,
		"suppressed":    a.Suppressed,
		"suppressed_by": a.SuppressedBy,
		"updated_at":    a.UpdatedAt,
		"resolved_at":   a.ResolvedAt,
	}).Error
}

func (r *alertRepo) channelToBiz(p *AlertChannelPO) *biz.AlertChannel {
	sec, _ := r.data.cipher.Decrypt(p.Secret)
	smtpPwd, _ := r.data.cipher.Decrypt(p.SMTPPassword)
	return &biz.AlertChannel{
		ID: p.ID, Name: p.Name, Kind: p.Kind, WebhookURL: p.WebhookURL,
		Secret: sec, Enabled: p.Enabled, Kinds: []string(p.Kinds),
		SMTPHost: p.SMTPHost, SMTPPort: p.SMTPPort, SMTPUser: p.SMTPUser,
		SMTPPassword: smtpPwd, SMTPFrom: p.SMTPFrom, SMTPTo: p.SMTPTo,
		CreatedAt: p.CreatedAt,
	}
}

func (r *alertRepo) ListChannels(ctx context.Context) ([]*biz.AlertChannel, error) {
	var pos []AlertChannelPO
	if err := r.data.db.WithContext(ctx).Order("id asc").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.AlertChannel, 0, len(pos))
	for i := range pos {
		out = append(out, r.channelToBiz(&pos[i]))
	}
	return out, nil
}

func (r *alertRepo) GetChannel(ctx context.Context, id uint) (*biz.AlertChannel, error) {
	var po AlertChannelPO
	err := r.data.db.WithContext(ctx).First(&po, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrControlNotFound
	}
	if err != nil {
		return nil, err
	}
	return r.channelToBiz(&po), nil
}

func (r *alertRepo) SaveChannel(ctx context.Context, c *biz.AlertChannel) (*biz.AlertChannel, error) {
	encSec, _ := r.data.cipher.Encrypt(c.Secret)
	encSMTP, _ := r.data.cipher.Encrypt(c.SMTPPassword)
	po := &AlertChannelPO{
		ID: c.ID, Name: c.Name, Kind: c.Kind, WebhookURL: c.WebhookURL,
		Secret: encSec, Enabled: c.Enabled, Kinds: StringList(c.Kinds),
		SMTPHost: c.SMTPHost, SMTPPort: c.SMTPPort, SMTPUser: c.SMTPUser,
		SMTPPassword: encSMTP, SMTPFrom: c.SMTPFrom, SMTPTo: c.SMTPTo,
		CreatedAt: c.CreatedAt,
	}
	if err := r.data.db.WithContext(ctx).Save(po).Error; err != nil {
		return nil, err
	}
	return r.channelToBiz(po), nil
}

func (r *alertRepo) DeleteChannel(ctx context.Context, id uint) error {
	return r.data.db.WithContext(ctx).Delete(&AlertChannelPO{}, id).Error
}

func (r *alertRepo) CreateSyslog(ctx context.Context, e *biz.SyslogEntry) error {
	po := &SyslogPO{
		SourceIP: e.SourceIP, DeviceID: e.DeviceID, DeviceName: e.DeviceName,
		Severity: e.Severity, Facility: e.Facility, Tag: e.Tag, Message: e.Message, ReceivedAt: e.ReceivedAt,
	}
	return r.data.db.WithContext(ctx).Create(po).Error
}

func (r *alertRepo) CreateSyslogBatch(ctx context.Context, entries []*biz.SyslogEntry) error {
	if len(entries) == 0 {
		return nil
	}
	rows := make([]SyslogPO, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, SyslogPO{
			SourceIP: e.SourceIP, DeviceID: e.DeviceID, DeviceName: e.DeviceName,
			Severity: e.Severity, Facility: e.Facility, Tag: e.Tag, Message: e.Message, ReceivedAt: e.ReceivedAt,
		})
	}
	return r.data.db.WithContext(ctx).CreateInBatches(rows, 200).Error
}

func (r *alertRepo) ListSyslogs(ctx context.Context, f biz.SyslogFilter, page, size int) ([]*biz.SyslogEntry, int64, error) {
	q := r.data.db.WithContext(ctx).Model(&SyslogPO{})
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("message LIKE ? OR tag LIKE ? OR device_name LIKE ? OR source_ip LIKE ?", like, like, like, like)
	}
	if f.SourceIP != "" {
		q = q.Where("source_ip = ?", f.SourceIP)
	}
	if f.MaxSeverity > 0 {
		q = q.Where("severity <= ?", f.MaxSeverity)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 200 {
		size = 50
	}
	var pos []SyslogPO
	if err := q.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&pos).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*biz.SyslogEntry, 0, len(pos))
	for _, p := range pos {
		out = append(out, &biz.SyslogEntry{
			ID: p.ID, SourceIP: p.SourceIP, DeviceID: p.DeviceID, DeviceName: p.DeviceName,
			Severity: p.Severity, Facility: p.Facility, Tag: p.Tag, Message: p.Message, ReceivedAt: p.ReceivedAt,
		})
	}
	return out, total, nil
}

func mwToBiz(p *MaintenanceWindowPO) *biz.MaintenanceWindow {
	ids := make([]uint, 0, len(p.DeviceIDs))
	for _, s := range p.DeviceIDs {
		if v, err := strconv.ParseUint(s, 10, 64); err == nil && v > 0 {
			ids = append(ids, uint(v))
		}
	}
	return &biz.MaintenanceWindow{
		ID: p.ID, Name: p.Name, Site: p.Site, DeviceIDs: ids,
		StartsAt: p.StartsAt, EndsAt: p.EndsAt, Reason: p.Reason,
		CreatedBy: p.CreatedBy, CreatedAt: p.CreatedAt,
	}
}

func (r *alertRepo) ListMaintenanceWindows(ctx context.Context) ([]*biz.MaintenanceWindow, error) {
	var pos []MaintenanceWindowPO
	if err := r.data.db.WithContext(ctx).Order("id desc").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.MaintenanceWindow, 0, len(pos))
	for i := range pos {
		out = append(out, mwToBiz(&pos[i]))
	}
	return out, nil
}

func (r *alertRepo) SaveMaintenanceWindow(ctx context.Context, w *biz.MaintenanceWindow) (*biz.MaintenanceWindow, error) {
	strIDs := make([]string, 0, len(w.DeviceIDs))
	for _, id := range w.DeviceIDs {
		if id > 0 {
			strIDs = append(strIDs, strconv.FormatUint(uint64(id), 10))
		}
	}
	po := &MaintenanceWindowPO{
		ID: w.ID, Name: w.Name, Site: w.Site, DeviceIDs: StringList(strIDs),
		StartsAt: w.StartsAt, EndsAt: w.EndsAt, Reason: w.Reason, CreatedBy: w.CreatedBy,
	}
	if err := r.data.db.WithContext(ctx).Save(po).Error; err != nil {
		return nil, err
	}
	return mwToBiz(po), nil
}

func (r *alertRepo) DeleteMaintenanceWindow(ctx context.Context, id uint) error {
	return r.data.db.WithContext(ctx).Delete(&MaintenanceWindowPO{}, id).Error
}

// ---------- 多渠道通知发送器 (企业微信 / 钉钉加签 / 飞书加签 / 通用 JSON / SMTP 邮件) ----------

type webhookNotifier struct{ client *http.Client }

func NewAlertNotifier() biz.AlertNotifier {
	return &webhookNotifier{client: &http.Client{Timeout: 8 * time.Second}}
}

func (n *webhookNotifier) Send(ctx context.Context, ch *biz.AlertChannel, a *biz.Alert) (string, error) {
	if ch.Kind == "smtp" {
		return sendSMTPEmail(ch, a)
	}
	if err := biz.ValidateWebhookURL(ch.WebhookURL, false); err != nil {
		return "", err
	}
	md := fmt.Sprintf("### [HopTrace %s] %s\n- **类型**: %s\n- **详情**: %s\n- **时间**: %s",
		strings.ToUpper(a.Severity), a.Title, a.Kind, a.Message, a.CreatedAt.Format("2006-01-02 15:04:05"))

	targetURL := ch.WebhookURL
	var payload any
	switch ch.Kind {
	case "wecom":
		payload = map[string]any{"msgtype": "markdown", "markdown": map[string]string{"content": md}}
	case "dingtalk":
		if strings.TrimSpace(ch.Secret) != "" {
			targetURL = signDingTalkURL(targetURL, ch.Secret, time.Now())
		}
		payload = map[string]any{"msgtype": "markdown", "markdown": map[string]string{"title": a.Title, "text": md}}
	case "feishu":
		body := map[string]any{
			"msg_type": "text",
			"content":  map[string]string{"text": fmt.Sprintf("[HopTrace %s] %s\n%s", strings.ToUpper(a.Severity), a.Title, a.Message)},
		}
		if strings.TrimSpace(ch.Secret) != "" {
			ts := time.Now().Unix()
			body["timestamp"] = strconv.FormatInt(ts, 10)
			body["sign"] = signFeishu(ch.Secret, ts)
		}
		payload = body
	default:
		payload = map[string]any{
			"id": a.ID, "kind": a.Kind, "severity": a.Severity, "title": a.Title,
			"message": a.Message, "target": a.TargetKey, "at": a.CreatedAt.Unix(),
		}
	}
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
	}
	return fmt.Sprintf("HTTP %d OK", resp.StatusCode), nil
}

// signDingTalkURL 按钉钉自定义机器人安全加签规范拼接 timestamp(ms) 与 URL 编码后的 HMAC-SHA256 签名。
func signDingTalkURL(rawURL, secret string, now time.Time) string {
	ts := now.UnixMilli()
	stringToSign := fmt.Sprintf("%d\n%s", ts, secret)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(stringToSign))
	sign := url.QueryEscape(base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	sep := "?"
	if strings.Contains(rawURL, "?") {
		sep = "&"
	}
	return fmt.Sprintf("%s%stimestamp=%d&sign=%s", rawURL, sep, ts, sign)
}

// signFeishu 按飞书自定义机器人加签规范计算 HMAC-SHA256(key = timestamp + "\n" + secret)。
func signFeishu(secret string, ts int64) string {
	key := fmt.Sprintf("%d\n%s", ts, secret)
	mac := hmac.New(sha256.New, []byte(key))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func sendSMTPEmail(ch *biz.AlertChannel, a *biz.Alert) (string, error) {
	host := strings.TrimSpace(ch.SMTPHost)
	port := ch.SMTPPort
	if port <= 0 {
		port = 587
	}
	from := strings.TrimSpace(ch.SMTPFrom)
	if from == "" {
		from = strings.TrimSpace(ch.SMTPUser)
	}
	var toList []string
	for _, r := range strings.Split(ch.SMTPTo, ",") {
		if r = strings.TrimSpace(r); r != "" {
			toList = append(toList, r)
		}
	}
	if host == "" || from == "" || len(toList) == 0 {
		return "", fmt.Errorf("incomplete SMTP configuration")
	}
	subject := fmt.Sprintf("[HopTrace %s] %s", strings.ToUpper(a.Severity), a.Title)
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n告警类型: %s\r\n告警级别: %s\r\n告警详情: %s\r\n发生时间: %s\r\n",
		from, strings.Join(toList, ", "), subject, a.Kind, a.Severity, a.Message, a.CreatedAt.Format("2006-01-02 15:04:05"))

	var auth smtp.Auth
	if ch.SMTPUser != "" {
		auth = smtp.PlainAuth("", ch.SMTPUser, ch.SMTPPassword, host)
	}
	if err := smtp.SendMail(fmt.Sprintf("%s:%d", host, port), auth, from, toList, []byte(msg)); err != nil {
		return "", err
	}
	return fmt.Sprintf("SMTP sent to %d recipient(s)", len(toList)), nil
}
