package data

import (
	"context"
	"errors"
	"strings"
	"time"

	"hoptrace/internal/biz"

	"gorm.io/gorm"
)

type AgentPO struct {
	ID              uint   `gorm:"primaryKey"`
	Name            string `gorm:"size:120;uniqueIndex"`
	Site            string `gorm:"size:100;index"`
	Description     string `gorm:"size:500"`
	TokenHash       string `gorm:"size:128;uniqueIndex"`
	Enabled         bool   `gorm:"index"`
	Version         string `gorm:"size:64"`
	Hostname        string `gorm:"size:120"`
	IP              string `gorm:"size:64"`
	LastHeartbeatAt *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func (AgentPO) TableName() string { return "agents" }

type AgentTaskPO struct {
	ID            uint   `gorm:"primaryKey"`
	AgentID       uint   `gorm:"index:idx_agtask_ag_st,priority:1"`
	Kind          string `gorm:"size:30"`
	DeviceID      uint   `gorm:"index"`
	MgmtIP        string `gorm:"size:64"`
	SNMPPort      int
	Vendor        string `gorm:"size:100"`
	Family        string `gorm:"size:30"`
	RefID         uint
	ControlAction string `gorm:"size:40"`
	IfIndex       int
	IfName        string `gorm:"size:100"`
	ParamValue    string `gorm:"size:200"`
	Protocol      string `gorm:"size:20"`
	Commands      string `gorm:"type:text"`
	Status        string `gorm:"size:20;index:idx_agtask_ag_st,priority:2"`
	LeasedAt      *time.Time
	CreatedAt     time.Time `gorm:"index"`
}

func (AgentTaskPO) TableName() string { return "agent_tasks" }

func agentToBiz(p *AgentPO) *biz.Agent {
	return &biz.Agent{
		ID:              p.ID,
		Name:            p.Name,
		Site:            p.Site,
		Description:     p.Description,
		TokenHash:       p.TokenHash,
		Enabled:         p.Enabled,
		Version:         p.Version,
		Hostname:        p.Hostname,
		IP:              p.IP,
		LastHeartbeatAt: p.LastHeartbeatAt,
		CreatedAt:       p.CreatedAt,
	}
}

func agentTaskToBiz(p *AgentTaskPO) *biz.AgentTask {
	return &biz.AgentTask{
		ID:            p.ID,
		AgentID:       p.AgentID,
		Kind:          p.Kind,
		DeviceID:      p.DeviceID,
		MgmtIP:        p.MgmtIP,
		SNMPPort:      p.SNMPPort,
		Vendor:        p.Vendor,
		Family:        p.Family,
		RefID:         p.RefID,
		ControlAction: p.ControlAction,
		IfIndex:       p.IfIndex,
		IfName:        p.IfName,
		ParamValue:    p.ParamValue,
		Protocol:      p.Protocol,
		Commands:      p.Commands,
		Status:        p.Status,
		CreatedAt:     p.CreatedAt,
	}
}

type agentRepo struct {
	data *Data
}

func NewAgentRepo(d *Data) biz.AgentRepo {
	return &agentRepo{data: d}
}

func (r *agentRepo) fillCounts(ctx context.Context, items []*biz.Agent) {
	if len(items) == 0 {
		return
	}
	ids := make([]uint, 0, len(items))
	for _, a := range items {
		ids = append(ids, a.ID)
	}
	type cntRow struct {
		AgentID uint
		Cnt     int
	}
	var devRows []cntRow
	_ = r.data.db.WithContext(ctx).Model(&DevicePO{}).
		Select("agent_id, count(*) as cnt").
		Where("agent_id IN ?", ids).
		Group("agent_id").Scan(&devRows).Error
	devMap := map[uint]int{}
	for _, x := range devRows {
		devMap[x.AgentID] = x.Cnt
	}

	var taskRows []cntRow
	_ = r.data.db.WithContext(ctx).Model(&AgentTaskPO{}).
		Select("agent_id, count(*) as cnt").
		Where("agent_id IN ? AND status IN ?", ids, []string{biz.AgentTaskPending, biz.AgentTaskLeased}).
		Group("agent_id").Scan(&taskRows).Error
	taskMap := map[uint]int{}
	for _, x := range taskRows {
		taskMap[x.AgentID] = x.Cnt
	}

	for _, a := range items {
		a.DeviceCount = devMap[a.ID]
		a.PendingTasks = taskMap[a.ID]
	}
}

func (r *agentRepo) List(ctx context.Context, f biz.AgentFilter) ([]*biz.Agent, error) {
	q := r.data.db.WithContext(ctx).Model(&AgentPO{})
	if s := strings.TrimSpace(f.Site); s != "" {
		q = q.Where("site = ?", s)
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR site LIKE ? OR hostname LIKE ? OR ip LIKE ? OR description LIKE ?", like, like, like, like, like)
	}
	if len(f.AllowedSites) > 0 {
		q = q.Where("site IN ?", f.AllowedSites)
	}
	var pos []AgentPO
	if err := q.Order("id asc").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.Agent, 0, len(pos))
	for i := range pos {
		out = append(out, agentToBiz(&pos[i]))
	}
	r.fillCounts(ctx, out)
	return out, nil
}

func (r *agentRepo) Get(ctx context.Context, id uint) (*biz.Agent, error) {
	var po AgentPO
	err := r.data.db.WithContext(ctx).First(&po, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrAgentNotFound
	}
	if err != nil {
		return nil, err
	}
	a := agentToBiz(&po)
	r.fillCounts(ctx, []*biz.Agent{a})
	return a, nil
}

func (r *agentRepo) FindByTokenHash(ctx context.Context, tokenHash string) (*biz.Agent, error) {
	var po AgentPO
	err := r.data.db.WithContext(ctx).Where("token_hash = ?", tokenHash).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrAgentUnauthorized
	}
	if err != nil {
		return nil, err
	}
	return agentToBiz(&po), nil
}

func (r *agentRepo) Create(ctx context.Context, a *biz.Agent) (*biz.Agent, error) {
	po := &AgentPO{
		Name:        a.Name,
		Site:        a.Site,
		Description: a.Description,
		TokenHash:   a.TokenHash,
		Enabled:     a.Enabled,
	}
	if err := r.data.db.WithContext(ctx).Create(po).Error; err != nil {
		return nil, err
	}
	return agentToBiz(po), nil
}

func (r *agentRepo) Update(ctx context.Context, a *biz.Agent) (*biz.Agent, error) {
	err := r.data.db.WithContext(ctx).Model(&AgentPO{}).Where("id = ?", a.ID).Updates(map[string]any{
		"name":        a.Name,
		"site":        a.Site,
		"description": a.Description,
		"token_hash":  a.TokenHash,
		"enabled":     a.Enabled,
	}).Error
	if err != nil {
		return nil, err
	}
	return r.Get(ctx, a.ID)
}

func (r *agentRepo) UpdateHeartbeat(ctx context.Context, id uint, version, hostname, ip string, now time.Time) error {
	updates := map[string]any{"last_heartbeat_at": now}
	if version != "" {
		updates["version"] = version
	}
	if hostname != "" {
		updates["hostname"] = hostname
	}
	if ip != "" {
		updates["ip"] = ip
	}
	return r.data.db.WithContext(ctx).Model(&AgentPO{}).Where("id = ?", id).Updates(updates).Error
}

func (r *agentRepo) Delete(ctx context.Context, id uint) error {
	return r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_ = tx.Model(&DevicePO{}).Where("agent_id = ?", id).Update("agent_id", 0).Error
		_ = tx.Model(&SitePO{}).Where("agent_id = ?", id).Update("agent_id", 0).Error
		_ = tx.Where("agent_id = ?", id).Delete(&AgentTaskPO{}).Error
		res := tx.Delete(&AgentPO{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return biz.ErrAgentNotFound
		}
		return nil
	})
}

func (r *agentRepo) EnqueueTask(ctx context.Context, t *biz.AgentTask) (*biz.AgentTask, error) {
	// 对同一设备的 poll_device 任务去重,避免待拉取队列重复堆积
	if t.Kind == biz.AgentTaskPollDevice {
		var exist AgentTaskPO
		err := r.data.db.WithContext(ctx).
			Where("agent_id = ? AND kind = ? AND device_id = ? AND status = ?", t.AgentID, t.Kind, t.DeviceID, biz.AgentTaskPending).
			First(&exist).Error
		if err == nil {
			return agentTaskToBiz(&exist), nil
		}
	}
	po := &AgentTaskPO{
		AgentID:       t.AgentID,
		Kind:          t.Kind,
		DeviceID:      t.DeviceID,
		MgmtIP:        t.MgmtIP,
		SNMPPort:      t.SNMPPort,
		Vendor:        t.Vendor,
		Family:        t.Family,
		RefID:         t.RefID,
		ControlAction: t.ControlAction,
		IfIndex:       t.IfIndex,
		IfName:        t.IfName,
		ParamValue:    t.ParamValue,
		Protocol:      t.Protocol,
		Commands:      t.Commands,
		Status:        biz.AgentTaskPending,
		CreatedAt:     time.Now(),
	}
	if err := r.data.db.WithContext(ctx).Create(po).Error; err != nil {
		return nil, err
	}
	return agentTaskToBiz(po), nil
}

func (r *agentRepo) LeasePendingTasks(ctx context.Context, agentID uint, limit int, now time.Time) ([]*biz.AgentTask, error) {
	var pos []AgentTaskPO
	err := r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 释放超过 5 分钟未回传的过期租约
		staleCutoff := now.Add(-5 * time.Minute)
		_ = tx.Model(&AgentTaskPO{}).
			Where("agent_id = ? AND status = ? AND leased_at < ?", agentID, biz.AgentTaskLeased, staleCutoff).
			Updates(map[string]any{"status": biz.AgentTaskPending, "leased_at": nil}).Error

		if err := tx.Where("agent_id = ? AND status = ?", agentID, biz.AgentTaskPending).
			Order("id asc").Limit(limit).Find(&pos).Error; err != nil {
			return err
		}
		if len(pos) == 0 {
			return nil
		}
		ids := make([]uint, 0, len(pos))
		for _, p := range pos {
			ids = append(ids, p.ID)
		}
		return tx.Model(&AgentTaskPO{}).Where("id IN ?", ids).Updates(map[string]any{
			"status":    biz.AgentTaskLeased,
			"leased_at": now,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	out := make([]*biz.AgentTask, 0, len(pos))
	for i := range pos {
		out = append(out, agentTaskToBiz(&pos[i]))
	}
	return out, nil
}

func (r *agentRepo) GetTask(ctx context.Context, id uint) (*biz.AgentTask, error) {
	var po AgentTaskPO
	err := r.data.db.WithContext(ctx).First(&po, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrAgentNotFound
	}
	if err != nil {
		return nil, err
	}
	return agentTaskToBiz(&po), nil
}

func (r *agentRepo) CompleteTask(ctx context.Context, id uint, status string) error {
	return r.data.db.WithContext(ctx).Model(&AgentTaskPO{}).Where("id = ?", id).Update("status", status).Error
}

func (r *agentRepo) ListTasks(ctx context.Context, agentID uint, status string, limit int) ([]*biz.AgentTask, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := r.data.db.WithContext(ctx).Model(&AgentTaskPO{})
	if agentID > 0 {
		q = q.Where("agent_id = ?", agentID)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var pos []AgentTaskPO
	if err := q.Order("id desc").Limit(limit).Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.AgentTask, 0, len(pos))
	for i := range pos {
		out = append(out, agentTaskToBiz(&pos[i]))
	}
	return out, nil
}
