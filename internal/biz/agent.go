package biz

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	AgentTaskPollDevice   = "poll_device"
	AgentTaskBackupConfig = "backup_config"
	AgentTaskExecControl  = "exec_control"

	AgentTaskPending = "pending"
	AgentTaskLeased  = "leased"
	AgentTaskDone    = "done"
	AgentTaskFailed  = "failed"
)

// Agent 分布式远程采集器 DO。
type Agent struct {
	ID              uint
	Name            string
	Site            string
	Description     string
	TokenHash       string
	Enabled         bool
	Status          string // online / offline
	Version         string
	Hostname        string
	IP              string
	DeviceCount     int
	PendingTasks    int
	LastHeartbeatAt *time.Time
	CreatedAt       time.Time
}

type AgentFilter struct {
	Site         string
	Status       string
	Keyword      string
	AllowedSites []string
}

// AgentTask 待远程 Agent 拉取执行的任务。
type AgentTask struct {
	ID            uint
	AgentID       uint
	Kind          string // poll_device / backup_config / exec_control
	DeviceID      uint
	MgmtIP        string
	SNMPPort      int
	Vendor        string
	Family        string
	RefID         uint
	ControlAction string
	IfIndex       int
	IfName        string
	ParamValue    string
	Protocol      string
	Commands      string
	Status        string
	SNMPCred      *Credential
	WriteCred     *WriteCredential
	CreatedAt     time.Time
}

type AgentSnapshotReport struct {
	TaskID       uint
	DeviceID     uint
	MgmtIP       string
	Error        string
	PingRttMs    float64
	PingLossPct  float64
	SnapshotJSON string
}

type AgentTrapReport struct {
	SourceIP   string
	TrapOID    string
	IfIndex    int
	Detail     string
	ReceivedAt time.Time
}

type AgentSyslogReport struct {
	SourceIP   string
	RawMessage string
	ReceivedAt time.Time
}

type AgentRepo interface {
	List(ctx context.Context, f AgentFilter) ([]*Agent, error)
	Get(ctx context.Context, id uint) (*Agent, error)
	FindByTokenHash(ctx context.Context, tokenHash string) (*Agent, error)
	Create(ctx context.Context, a *Agent) (*Agent, error)
	Update(ctx context.Context, a *Agent) (*Agent, error)
	UpdateHeartbeat(ctx context.Context, id uint, version, hostname, ip string, now time.Time) error
	Delete(ctx context.Context, id uint) error

	EnqueueTask(ctx context.Context, t *AgentTask) (*AgentTask, error)
	LeasePendingTasks(ctx context.Context, agentID uint, limit int, now time.Time) ([]*AgentTask, error)
	GetTask(ctx context.Context, id uint) (*AgentTask, error)
	CompleteTask(ctx context.Context, id uint, status string) error
	ListTasks(ctx context.Context, agentID uint, status string, limit int) ([]*AgentTask, error)
}

// AgentUsecase 远程采集器管理、任务分发与数据回传编排。
type AgentUsecase struct {
	repo    AgentRepo
	devices DeviceRepo
	sites   SiteRepo
	creds   CredentialRepo
	ctrl    ControlRepo
	backups BackupRepo
	alerts  *AlertUsecase
	poll    *PollUsecase
	opts    Options
}

func NewAgentUsecase(
	repo AgentRepo,
	devices DeviceRepo,
	sites SiteRepo,
	creds CredentialRepo,
	ctrl ControlRepo,
	backups BackupRepo,
	alerts *AlertUsecase,
	poll *PollUsecase,
	backupUC *BackupUsecase,
	ctrlUC *ControlUsecase,
	opts Options,
) *AgentUsecase {
	uc := &AgentUsecase{
		repo: repo, devices: devices, sites: sites, creds: creds,
		ctrl: ctrl, backups: backups, alerts: alerts, poll: poll, opts: opts.withDefaults(),
	}
	if poll != nil {
		poll.SetAgentDispatcher(uc)
	}
	if backupUC != nil {
		backupUC.SetAgentDispatcher(uc)
	}
	if ctrlUC != nil {
		ctrlUC.SetAgentDispatcher(uc)
	}
	return uc
}

func hashAgentToken(raw string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}

func generateAgentToken() (raw, hash string, err error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	raw = "htag_" + hex.EncodeToString(b)
	return raw, hashAgentToken(raw), nil
}

func computeAgentStatus(a *Agent, now time.Time) string {
	if !a.Enabled || a.LastHeartbeatAt == nil {
		return StatusOffline
	}
	if now.Sub(*a.LastHeartbeatAt) <= 2*time.Minute {
		return StatusOnline
	}
	return StatusOffline
}

func (uc *AgentUsecase) List(ctx context.Context, f AgentFilter) ([]*Agent, error) {
	if allowed, restricted := AllowedSitesFromContext(ctx); restricted {
		if f.Site != "" && !SiteAllowed(ctx, f.Site) {
			return []*Agent{}, nil
		}
		f.AllowedSites = allowed
	}
	items, err := uc.repo.List(ctx, f)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]*Agent, 0, len(items))
	for _, a := range items {
		a.Status = computeAgentStatus(a, now)
		if f.Status != "" && a.Status != f.Status {
			continue
		}
		out = append(out, a)
	}
	return out, nil
}

func (uc *AgentUsecase) Create(ctx context.Context, name, site, desc string) (*Agent, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, "", ErrAgentInvalid
	}
	rawTok, hash, err := generateAgentToken()
	if err != nil {
		return nil, "", err
	}
	created, err := uc.repo.Create(ctx, &Agent{
		Name:        name,
		Site:        strings.TrimSpace(site),
		Description: strings.TrimSpace(desc),
		TokenHash:   hash,
		Enabled:     true,
		CreatedAt:   time.Now(),
	})
	if err != nil {
		return nil, "", err
	}
	created.Status = computeAgentStatus(created, time.Now())
	return created, rawTok, nil
}

func (uc *AgentUsecase) Update(ctx context.Context, id uint, name, site, desc string, enabled bool, enabledSpec bool) (*Agent, error) {
	cur, err := uc.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if n := strings.TrimSpace(name); n != "" {
		cur.Name = n
	}
	cur.Site = strings.TrimSpace(site)
	cur.Description = strings.TrimSpace(desc)
	if enabledSpec {
		cur.Enabled = enabled
	}
	updated, err := uc.repo.Update(ctx, cur)
	if err != nil {
		return nil, err
	}
	updated.Status = computeAgentStatus(updated, time.Now())
	return updated, nil
}

func (uc *AgentUsecase) RotateToken(ctx context.Context, id uint) (*Agent, string, error) {
	cur, err := uc.repo.Get(ctx, id)
	if err != nil {
		return nil, "", err
	}
	rawTok, hash, err := generateAgentToken()
	if err != nil {
		return nil, "", err
	}
	cur.TokenHash = hash
	updated, err := uc.repo.Update(ctx, cur)
	if err != nil {
		return nil, "", err
	}
	updated.Status = computeAgentStatus(updated, time.Now())
	return updated, rawTok, nil
}

func (uc *AgentUsecase) Delete(ctx context.Context, id uint) error {
	return uc.repo.Delete(ctx, id)
}

func (uc *AgentUsecase) ListTasks(ctx context.Context, agentID uint, status string, limit int) ([]*AgentTask, map[uint]string, error) {
	tasks, err := uc.repo.ListTasks(ctx, agentID, strings.TrimSpace(status), limit)
	if err != nil {
		return nil, nil, err
	}
	agents, _ := uc.repo.List(ctx, AgentFilter{})
	names := make(map[uint]string, len(agents))
	for _, a := range agents {
		names[a.ID] = a.Name
	}
	return tasks, names, nil
}

func (uc *AgentUsecase) Authenticate(ctx context.Context, rawToken string) (*Agent, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil, ErrAgentUnauthorized
	}
	ag, err := uc.repo.FindByTokenHash(ctx, hashAgentToken(rawToken))
	if err != nil || ag == nil || !ag.Enabled {
		return nil, ErrAgentUnauthorized
	}
	return ag, nil
}

// ResolveDeviceAgentID 查找设备绑定的远程 Agent(优先设备级 AgentID, 其次所属站点级 AgentID)。
func (uc *AgentUsecase) ResolveDeviceAgentID(ctx context.Context, d *Device) uint {
	if d == nil {
		return 0
	}
	if d.AgentID > 0 {
		if ag, err := uc.repo.Get(ctx, d.AgentID); err == nil && ag != nil && ag.Enabled {
			return ag.ID
		}
	}
	if strings.TrimSpace(d.Site) != "" && uc.sites != nil {
		if st, err := uc.sites.FindByName(ctx, d.Site); err == nil && st != nil && st.AgentID > 0 {
			if ag, err := uc.repo.Get(ctx, st.AgentID); err == nil && ag != nil && ag.Enabled {
				return ag.ID
			}
		}
	}
	return 0
}

// EnqueueDevicePoll 将绑定了远程 Agent 的设备采集任务投入对应 Agent 待拉取队列。
func (uc *AgentUsecase) EnqueueDevicePoll(ctx context.Context, d *Device) (bool, error) {
	agID := uc.ResolveDeviceAgentID(ctx, d)
	if agID == 0 {
		return false, nil
	}
	port := d.SNMPPort
	if port <= 0 {
		port = 161
	}
	_, err := uc.repo.EnqueueTask(ctx, &AgentTask{
		AgentID:  agID,
		Kind:     AgentTaskPollDevice,
		DeviceID: d.ID,
		MgmtIP:   d.MgmtIP,
		SNMPPort: port,
		Vendor:   d.Vendor,
		Family:   d.Family,
		Status:   AgentTaskPending,
	})
	return true, err
}

func (uc *AgentUsecase) EnqueueBackup(ctx context.Context, d *Device) (*AgentTask, error) {
	agID := uc.ResolveDeviceAgentID(ctx, d)
	if agID == 0 {
		return nil, nil
	}
	return uc.repo.EnqueueTask(ctx, &AgentTask{
		AgentID:  agID,
		Kind:     AgentTaskBackupConfig,
		DeviceID: d.ID,
		MgmtIP:   d.MgmtIP,
		Vendor:   d.Vendor,
		Family:   d.Family,
		Status:   AgentTaskPending,
	})
}

func (uc *AgentUsecase) EnqueueControl(ctx context.Context, d *Device, act *ControlAction, commands string) (*AgentTask, error) {
	agID := uc.ResolveDeviceAgentID(ctx, d)
	if agID == 0 {
		return nil, nil
	}
	return uc.repo.EnqueueTask(ctx, &AgentTask{
		AgentID:       agID,
		Kind:          AgentTaskExecControl,
		DeviceID:      d.ID,
		MgmtIP:        d.MgmtIP,
		Vendor:        d.Vendor,
		Family:        d.Family,
		RefID:         act.ID,
		ControlAction: act.Action,
		IfIndex:       act.IfIndex,
		IfName:        act.IfName,
		ParamValue:    act.ParamValue,
		Protocol:      act.Protocol,
		Commands:      commands,
		Status:        AgentTaskPending,
	})
}

// ---------- Agent gRPC 通道处理 ----------

func (uc *AgentUsecase) Heartbeat(ctx context.Context, rawToken, version, hostname, ip string) (*Agent, int, error) {
	ag, err := uc.Authenticate(ctx, rawToken)
	if err != nil {
		return nil, 0, err
	}
	now := time.Now()
	if ip == "" {
		ip = ClientIPFromContext(ctx)
	}
	if err := uc.repo.UpdateHeartbeat(ctx, ag.ID, version, hostname, ip, now); err != nil {
		return nil, 0, err
	}
	ag.LastHeartbeatAt = &now
	ag.Status = StatusOnline
	return ag, int(uc.opts.PollInterval.Seconds()), nil
}

func (uc *AgentUsecase) PullTasks(ctx context.Context, rawToken string, maxTasks int) ([]*AgentTask, error) {
	ag, err := uc.Authenticate(ctx, rawToken)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	_ = uc.repo.UpdateHeartbeat(ctx, ag.ID, ag.Version, ag.Hostname, firstNonEmpty(ClientIPFromContext(ctx), ag.IP), now)
	if maxTasks <= 0 || maxTasks > 100 {
		maxTasks = 25
	}
	tasks, err := uc.repo.LeasePendingTasks(ctx, ag.ID, maxTasks, now)
	if err != nil {
		return nil, err
	}
	// 为每条任务填充解密后的 SNMP / Write 凭据, 使无状态远程 Agent 可直接访问内网交换机
	for _, t := range tasks {
		dev, dErr := uc.devices.Get(ctx, t.DeviceID)
		if dErr != nil {
			continue
		}
		if t.Kind == AgentTaskPollDevice && dev.CredentialID > 0 && uc.creds != nil {
			if c, err := uc.creds.Get(ctx, dev.CredentialID); err == nil {
				t.SNMPCred = c
			}
		}
		if (t.Kind == AgentTaskBackupConfig || t.Kind == AgentTaskExecControl) && uc.ctrl != nil {
			if dev.WriteCredentialID > 0 {
				t.WriteCred, _ = uc.ctrl.GetWriteCredential(ctx, dev.WriteCredentialID)
			}
			if t.WriteCred == nil {
				if all, err := uc.ctrl.ListWriteCredentials(ctx); err == nil && len(all) > 0 {
					t.WriteCred = all[0]
					for _, wc := range all {
						if t.Protocol != "" && wc.Protocol == t.Protocol {
							t.WriteCred = wc
							break
						}
					}
				}
			}
		}
	}
	return tasks, nil
}

func (uc *AgentUsecase) ReportSnapshots(ctx context.Context, rawToken string, items []AgentSnapshotReport) (int, error) {
	ag, err := uc.Authenticate(ctx, rawToken)
	if err != nil {
		return 0, err
	}
	accepted := 0
	for _, item := range items {
		if item.TaskID > 0 {
			st := AgentTaskDone
			if item.Error != "" {
				st = AgentTaskFailed
			}
			_ = uc.repo.CompleteTask(ctx, item.TaskID, st)
		}
		dev, err := uc.devices.Get(ctx, item.DeviceID)
		if err != nil {
			continue
		}
		if strings.TrimSpace(item.Error) != "" {
			_ = uc.devices.RecordFailure(ctx, dev.ID, item.Error, 2)
			continue
		}
		var snap Snapshot
		if err := json.Unmarshal([]byte(item.SnapshotJSON), &snap); err != nil {
			_ = uc.devices.RecordFailure(ctx, dev.ID, "invalid agent snapshot: "+err.Error(), 2)
			continue
		}
		if item.PingRttMs > 0 {
			snap.PingRttMs = item.PingRttMs
		}
		snap.PingLossPct = item.PingLossPct
		applySnapshot(dev, &snap)
		if err := uc.devices.SaveSnapshot(ctx, dev, &snap); err == nil {
			accepted++
		}
	}
	if accepted > 0 && uc.poll != nil {
		_ = uc.poll.RefreshWithNotice(ctx, "agent", ag.Name, fmt.Sprintf("远程 Agent %s 上报 %d 台设备快照", ag.Name, accepted))
	}
	return accepted, nil
}

func (uc *AgentUsecase) ReportTaskResult(ctx context.Context, rawToken string, taskID uint, ok bool, output, errMsg string) error {
	if _, err := uc.Authenticate(ctx, rawToken); err != nil {
		return err
	}
	task, err := uc.repo.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	status := AgentTaskDone
	if !ok {
		status = AgentTaskFailed
	}
	_ = uc.repo.CompleteTask(ctx, taskID, status)

	switch task.Kind {
	case AgentTaskBackupConfig:
		if uc.backups == nil {
			return nil
		}
		devName := task.MgmtIP
		if d, err := uc.devices.Get(ctx, task.DeviceID); err == nil && d.Name != "" {
			devName = d.Name
		}
		b := &ConfigBackup{
			DeviceID:   task.DeviceID,
			DeviceName: devName,
			Trigger:    "agent",
			CreatedAt:  time.Now(),
		}
		if !ok {
			b.Status = "failed"
			b.Error = firstNonEmpty(errMsg, "agent backup failed")
		} else {
			sum := sha256.Sum256([]byte(output))
			hash := hex.EncodeToString(sum[:])
			changed := true
			if prev, pErr := uc.backups.LatestBackup(ctx, task.DeviceID); pErr == nil && prev != nil && prev.SHA256 == hash {
				changed = false
			}
			b.Status = "ok"
			b.SHA256 = hash
			b.SizeBytes = len(output)
			b.Changed = changed
			b.Content = output
		}
		_, _ = uc.backups.CreateBackup(ctx, b)

	case AgentTaskExecControl:
		if uc.ctrl == nil || task.RefID == 0 {
			return nil
		}
		act, err := uc.ctrl.GetAction(ctx, task.RefID)
		if err != nil {
			return nil
		}
		now := time.Now()
		act.ExecutedAt = &now
		if ok {
			act.Status = ControlExecuted
			act.ResultLog = output
		} else {
			act.Status = ControlFailed
			act.ResultLog = firstNonEmpty(errMsg, output)
		}
		_ = uc.ctrl.UpdateAction(ctx, act)
	}
	return nil
}

func (uc *AgentUsecase) ReportEvents(ctx context.Context, rawToken string, traps []AgentTrapReport, syslogs []AgentSyslogReport) error {
	ag, err := uc.Authenticate(ctx, rawToken)
	if err != nil {
		return err
	}
	for _, tr := range traps {
		if dev, err := uc.devices.FindByIP(ctx, strings.TrimSpace(tr.SourceIP)); err == nil && dev != nil && dev.Managed {
			_, _ = uc.EnqueueDevicePoll(ctx, dev)
		}
	}
	if uc.alerts != nil {
		for _, sl := range syslogs {
			var devID uint
			var devName string
			if dev, err := uc.devices.FindByIP(ctx, strings.TrimSpace(sl.SourceIP)); err == nil && dev != nil {
				devID, devName = dev.ID, dev.Name
			}
			at := sl.ReceivedAt
			if at.IsZero() {
				at = time.Now()
			}
			uc.alerts.RecordSyslog(ctx, &SyslogEntry{
				SourceIP:   sl.SourceIP,
				DeviceID:   devID,
				DeviceName: firstNonEmpty(devName, ag.Name),
				Severity:   5,
				Facility:   "agent",
				Tag:        "AGENT_FWD",
				Message:    sl.RawMessage,
				ReceivedAt: at,
			})
		}
	}
	return nil
}
