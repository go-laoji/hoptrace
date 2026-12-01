package data

import (
	"context"
	"encoding/json"
	"time"

	"hoptrace/internal/biz"

	"gorm.io/gorm"
)

type InspectionReportPO struct {
	ID                uint      `gorm:"primaryKey"`
	Title             string    `gorm:"size:200"`
	Site              string    `gorm:"size:100;index"`
	Period            string    `gorm:"size:32"`
	HealthScore       int
	Summary           string    `gorm:"size:1000"`
	DevicesTotal      int64
	DevicesOnline     int64
	DevicesOffline    int64
	EndpointsTotal    int64
	EndpointsOnline   int64
	OpenAlerts        int64
	CriticalAlerts    int64
	IPConflicts       int64
	BindingViolations int64
	OpticalWarnings   int64
	BackupChanges7d   int64
	RisksJSON         string    `gorm:"type:text"`
	TopIfsJSON        string    `gorm:"type:text"`
	ContentMarkdown   string    `gorm:"type:text"`
	CreatedBy         string    `gorm:"size:100"`
	CreatedAt         time.Time `gorm:"index"`
}

func (InspectionReportPO) TableName() string { return "inspection_reports" }

type reportRepo struct {
	data *Data
}

func NewReportRepo(d *Data) biz.ReportRepo {
	return &reportRepo{data: d}
}

func reportToBiz(p *InspectionReportPO) *biz.InspectionReport {
	var risks []biz.ReportRiskItem
	if p.RisksJSON != "" {
		_ = json.Unmarshal([]byte(p.RisksJSON), &risks)
	}
	var topIfs []*biz.HotInterface
	if p.TopIfsJSON != "" {
		_ = json.Unmarshal([]byte(p.TopIfsJSON), &topIfs)
	}
	return &biz.InspectionReport{
		ID:                p.ID,
		Title:             p.Title,
		Site:              p.Site,
		Period:            p.Period,
		HealthScore:       p.HealthScore,
		Summary:           p.Summary,
		DevicesTotal:      p.DevicesTotal,
		DevicesOnline:     p.DevicesOnline,
		DevicesOffline:    p.DevicesOffline,
		EndpointsTotal:    p.EndpointsTotal,
		EndpointsOnline:   p.EndpointsOnline,
		OpenAlerts:        p.OpenAlerts,
		CriticalAlerts:    p.CriticalAlerts,
		IPConflicts:       p.IPConflicts,
		BindingViolations: p.BindingViolations,
		OpticalWarnings:   p.OpticalWarnings,
		BackupChanges7d:   p.BackupChanges7d,
		Risks:             risks,
		TopInterfaces:     topIfs,
		ContentMarkdown:   p.ContentMarkdown,
		CreatedBy:         p.CreatedBy,
		CreatedAt:         p.CreatedAt,
	}
}

func (r *reportRepo) Create(ctx context.Context, rep *biz.InspectionReport) (*biz.InspectionReport, error) {
	risksRaw, _ := json.Marshal(rep.Risks)
	topRaw, _ := json.Marshal(rep.TopInterfaces)
	po := &InspectionReportPO{
		Title:             rep.Title,
		Site:              rep.Site,
		Period:            rep.Period,
		HealthScore:       rep.HealthScore,
		Summary:           rep.Summary,
		DevicesTotal:      rep.DevicesTotal,
		DevicesOnline:     rep.DevicesOnline,
		DevicesOffline:    rep.DevicesOffline,
		EndpointsTotal:    rep.EndpointsTotal,
		EndpointsOnline:   rep.EndpointsOnline,
		OpenAlerts:        rep.OpenAlerts,
		CriticalAlerts:    rep.CriticalAlerts,
		IPConflicts:       rep.IPConflicts,
		BindingViolations: rep.BindingViolations,
		OpticalWarnings:   rep.OpticalWarnings,
		BackupChanges7d:   rep.BackupChanges7d,
		RisksJSON:         string(risksRaw),
		TopIfsJSON:        string(topRaw),
		ContentMarkdown:   rep.ContentMarkdown,
		CreatedBy:         rep.CreatedBy,
		CreatedAt:         rep.CreatedAt,
	}
	if po.CreatedAt.IsZero() {
		po.CreatedAt = time.Now()
	}
	if err := r.data.db.WithContext(ctx).Create(po).Error; err != nil {
		return nil, err
	}
	return reportToBiz(po), nil
}

func (r *reportRepo) Get(ctx context.Context, id uint) (*biz.InspectionReport, error) {
	var po InspectionReportPO
	if err := r.data.db.WithContext(ctx).First(&po, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, biz.ErrReportNotFound
		}
		return nil, err
	}
	return reportToBiz(&po), nil
}

func (r *reportRepo) List(ctx context.Context, site string, page, size int) ([]*biz.InspectionReport, int64, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 20
	}
	q := r.data.db.WithContext(ctx).Model(&InspectionReportPO{})
	if site != "" {
		q = q.Where("site = ?", site)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var pos []InspectionReportPO
	if err := q.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&pos).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*biz.InspectionReport, 0, len(pos))
	for i := range pos {
		out = append(out, reportToBiz(&pos[i]))
	}
	return out, total, nil
}

func (r *reportRepo) Delete(ctx context.Context, id uint) error {
	return r.data.db.WithContext(ctx).Delete(&InspectionReportPO{}, id).Error
}
