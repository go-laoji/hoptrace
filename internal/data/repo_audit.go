package data

import (
	"context"
	"strings"
	"time"

	"hoptrace/internal/biz"
)

type AuditLogPO struct {
	ID        uint      `gorm:"primaryKey"`
	Username  string    `gorm:"size:100;index"`
	Role      string    `gorm:"size:20"`
	Action    string    `gorm:"size:64;index"`
	Resource  string    `gorm:"size:64;index"`
	TargetID  string    `gorm:"size:100"`
	Detail    string    `gorm:"size:1000"`
	ClientIP  string    `gorm:"size:64"`
	Status    string    `gorm:"size:20"`
	CreatedAt time.Time `gorm:"index"`
}

func (AuditLogPO) TableName() string { return "audit_logs" }

type auditRepo struct {
	data *Data
}

func NewAuditRepo(d *Data) biz.AuditRepo {
	return &auditRepo{data: d}
}

func (r *auditRepo) Create(ctx context.Context, entry *biz.AuditLog) error {
	now := entry.CreatedAt
	if now.IsZero() {
		now = time.Now()
	}
	po := &AuditLogPO{
		Username:  entry.Username,
		Role:      entry.Role,
		Action:    entry.Action,
		Resource:  entry.Resource,
		TargetID:  entry.TargetID,
		Detail:    entry.Detail,
		ClientIP:  entry.ClientIP,
		Status:    entry.Status,
		CreatedAt: now,
	}
	return r.data.db.WithContext(ctx).Create(po).Error
}

func (r *auditRepo) List(ctx context.Context, f biz.AuditFilter, page, size int) ([]*biz.AuditLog, int64, error) {
	q := r.data.db.WithContext(ctx).Model(&AuditLogPO{})
	if u := strings.TrimSpace(f.Username); u != "" {
		q = q.Where("username = ?", u)
	}
	if a := strings.TrimSpace(f.Action); a != "" {
		q = q.Where("action = ?", a)
	}
	if res := strings.TrimSpace(f.Resource); res != "" {
		q = q.Where("resource = ?", res)
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("username LIKE ? OR detail LIKE ? OR target_id LIKE ? OR client_ip LIKE ?", like, like, like, like)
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
	var pos []AuditLogPO
	if err := q.Order("created_at desc, id desc").Offset((page - 1) * size).Limit(size).Find(&pos).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*biz.AuditLog, 0, len(pos))
	for i := range pos {
		p := &pos[i]
		out = append(out, &biz.AuditLog{
			ID: p.ID, Username: p.Username, Role: p.Role, Action: p.Action,
			Resource: p.Resource, TargetID: p.TargetID, Detail: p.Detail,
			ClientIP: p.ClientIP, Status: p.Status, CreatedAt: p.CreatedAt,
		})
	}
	return out, total, nil
}
