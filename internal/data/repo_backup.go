package data

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"hoptrace/internal/biz"
	"hoptrace/internal/conf"

	"golang.org/x/crypto/ssh"
	"gorm.io/gorm"
)

type ConfigBackupPO struct {
	ID         uint   `gorm:"primaryKey"`
	DeviceID   uint   `gorm:"index"`
	DeviceName string `gorm:"size:200"`
	SHA256     string `gorm:"size:64"`
	SizeBytes  int
	Changed    bool
	Trigger    string    `gorm:"size:20"`
	Status     string    `gorm:"size:20"`
	Error      string    `gorm:"size:500"`
	Content    string    `gorm:"type:text"`
	CreatedAt  time.Time `gorm:"index"`
}

func (ConfigBackupPO) TableName() string { return "config_backups" }

func backupToBiz(p *ConfigBackupPO, withContent bool) *biz.ConfigBackup {
	b := &biz.ConfigBackup{
		ID: p.ID, DeviceID: p.DeviceID, DeviceName: p.DeviceName, SHA256: p.SHA256,
		SizeBytes: p.SizeBytes, Changed: p.Changed, Trigger: p.Trigger,
		Status: p.Status, Error: p.Error, CreatedAt: p.CreatedAt,
	}
	if withContent {
		b.Content = p.Content
	}
	return b
}

type backupRepo struct{ data *Data }

func NewBackupRepo(d *Data) biz.BackupRepo { return &backupRepo{data: d} }

func (r *backupRepo) ListBackups(ctx context.Context, deviceID uint, page, size int) ([]*biz.ConfigBackup, int64, error) {
	q := r.data.db.WithContext(ctx).Model(&ConfigBackupPO{})
	if deviceID != 0 {
		q = q.Where("device_id = ?", deviceID)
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
	var pos []ConfigBackupPO
	if err := q.Select("id, device_id, device_name, sha256, size_bytes, changed, trigger, status, error, created_at").
		Order("id desc").Offset((page - 1) * size).Limit(size).Find(&pos).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*biz.ConfigBackup, 0, len(pos))
	for i := range pos {
		out = append(out, backupToBiz(&pos[i], false))
	}
	return out, total, nil
}

func (r *backupRepo) GetBackup(ctx context.Context, id uint) (*biz.ConfigBackup, error) {
	var po ConfigBackupPO
	err := r.data.db.WithContext(ctx).First(&po, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrControlNotFound
	}
	if err != nil {
		return nil, err
	}
	return backupToBiz(&po, true), nil
}

func (r *backupRepo) LatestBackup(ctx context.Context, deviceID uint) (*biz.ConfigBackup, error) {
	var po ConfigBackupPO
	err := r.data.db.WithContext(ctx).
		Where("device_id = ? AND status = ?", deviceID, "ok").
		Order("id desc").First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return backupToBiz(&po, false), nil
}

func (r *backupRepo) CreateBackup(ctx context.Context, b *biz.ConfigBackup) (*biz.ConfigBackup, error) {
	po := &ConfigBackupPO{
		DeviceID: b.DeviceID, DeviceName: b.DeviceName, SHA256: b.SHA256,
		SizeBytes: b.SizeBytes, Changed: b.Changed, Trigger: b.Trigger,
		Status: b.Status, Error: b.Error, Content: b.Content, CreatedAt: b.CreatedAt,
	}
	if err := r.data.db.WithContext(ctx).Create(po).Error; err != nil {
		return nil, err
	}
	return backupToBiz(po, false), nil
}

// ---------- 配置拉取器 (SSH CLI / 模拟模式) ----------

type configFetcher struct{ simulate bool }

func NewConfigFetcher(c *conf.Collector) biz.ConfigFetcher {
	return &configFetcher{simulate: c.GetSimulate()}
}

func (f *configFetcher) FetchRunningConfig(ctx context.Context, dev *biz.Device, cred *biz.WriteCredential) (string, error) {
	if f.simulate {
		return buildSimulatedConfig(dev), nil
	}
	if cred == nil {
		return "", fmt.Errorf("未配置 SSH 写/管理凭据，请先在「管控与审批 → 写凭据」中添加 SSH 账号")
	}
	port := cred.Port
	if port <= 0 || cred.Protocol == biz.ProtoNetconf || cred.Protocol == biz.ProtoSNMP {
		port = 22
	}
	fetchCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	conn, err := dialSSHContext(fetchCtx, fmt.Sprintf("%s:%d", dev.MgmtIP, port), cred)
	if err != nil {
		return "", err
	}
	defer conn.Close()

	sess, err := conn.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()

	_ = sess.RequestPty("vt100", 80, 200, ssh.TerminalModes{ssh.ECHO: 0})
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

	lines := strings.Split(runningConfigCommand(dev.Vendor, cred.EnablePassword), "\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		_, _ = io.WriteString(stdin, line+"\n")
		time.Sleep(50 * time.Millisecond)
	}
	_ = stdin.Close()

	waitCh := make(chan error, 1)
	go func() { waitCh <- sess.Wait() }()
	select {
	case <-fetchCtx.Done():
		_ = sess.Close()
		return "", fetchCtx.Err()
	case <-waitCh:
	}

	cleaned := cleanRunningConfig(out.String())
	if len(strings.TrimSpace(cleaned)) < 20 || detectCLIError(cleaned) != "" {
		return "", fmt.Errorf("invalid or empty configuration output from %s", dev.MgmtIP)
	}
	return cleaned, nil
}

func buildSimulatedConfig(dev *biz.Device) string {
	switch strings.ToLower(strings.TrimSpace(dev.Vendor)) {
	case "cisco", "ruijie":
		return fmt.Sprintf("!\nhostname %s\n!\nspanning-tree mode rapid-pvst\nlldp run\n!\ninterface Vlan1\n ip address %s 255.255.255.0\n!\nend\n", dev.Name, dev.MgmtIP)
	default:
		return fmt.Sprintf("#\n!Software Version %s\nsysname %s\n#\nlldp enable\nsnmp-agent\nsnmp-agent trap enable\n#\ninterface Vlanif140\n ip address %s 255.255.255.0\n#\nreturn\n",
			firstNonEmpty(dev.OSVersion, "V200R011C10SPC600"), dev.Name, dev.MgmtIP)
	}
}

func cleanRunningConfig(raw string) string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	out := make([]string, 0, len(lines))
	started := false
	for _, l := range lines {
		trimmed := strings.TrimSpace(l)
		if !started {
			if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "!") ||
				strings.HasPrefix(trimmed, "version ") || strings.HasPrefix(trimmed, "sysname ") ||
				strings.HasPrefix(trimmed, "hostname ") || strings.HasPrefix(trimmed, "config ") {
				started = true
			} else {
				continue
			}
		}
		out = append(out, l)
	}
	if len(out) == 0 {
		return strings.TrimSpace(raw)
	}
	return strings.TrimSpace(strings.Join(out, "\n")) + "\n"
}

func runningConfigCommand(vendor, enablePwd string) string {
	prefix := ""
	if enablePwd != "" {
		prefix = "enable\n" + enablePwd + "\n"
	}
	switch strings.ToLower(strings.TrimSpace(vendor)) {
	case "ruijie", "cisco", "arista", "zte":
		return prefix + "terminal length 0\nshow running-config\nexit\n"
	case "juniper":
		return "set cli screen-length 0\nshow configuration\nexit\n"
	case "fortinet":
		return "config system console\nset output standard\nend\nshow full-configuration\nexit\n"
	case "mikrotik":
		return "/export\nquit\n"
	default:
		return prefix + "screen-length 0 temporary\ndisplay current-configuration\nquit\n"
	}
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
