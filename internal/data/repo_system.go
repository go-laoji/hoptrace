package data

import (
	"context"
	"time"

	"hoptrace/internal/biz"
)

type systemRepo struct {
	data *Data
}

func NewSystemRepo(d *Data) biz.SystemRepo {
	return &systemRepo{data: d}
}

func (r *systemRepo) Ping(ctx context.Context) error {
	sqlDB, err := r.data.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

func (r *systemRepo) RuntimeStats(ctx context.Context) (biz.RuntimeStats, error) {
	var out biz.RuntimeStats
	db := r.data.db.WithContext(ctx)

	type statusRow struct {
		Status  string
		Managed bool
		Cnt     int64
	}
	var devRows []statusRow
	if err := db.Model(&DevicePO{}).Select("status, managed, count(*) as cnt").Group("status, managed").Scan(&devRows).Error; err == nil {
		for _, row := range devRows {
			if !row.Managed {
				out.DevicesUnmanaged += row.Cnt
				continue
			}
			if row.Status == biz.StatusOnline {
				out.DevicesOnline += row.Cnt
			} else {
				out.DevicesOffline += row.Cnt
			}
		}
	}

	type epRow struct {
		Status string
		Cnt    int64
	}
	var epRows []epRow
	if err := db.Model(&EndpointPO{}).Select("status, count(*) as cnt").Group("status").Scan(&epRows).Error; err == nil {
		for _, row := range epRows {
			if row.Status == biz.EndpointOnline {
				out.EndpointsOnline += row.Cnt
			} else {
				out.EndpointsOffline += row.Cnt
			}
		}
	}

	_ = db.Model(&AlertPO{}).Where("status IN ?", []string{"open", "acked"}).Count(&out.AlertsOpen).Error

	if db.Migrator().HasTable("agents") {
		cutoff := time.Now().Add(-2 * time.Minute)
		_ = db.Table("agents").Where("enabled = ? AND last_heartbeat_at >= ?", true, cutoff).Count(&out.AgentsOnline).Error
	}
	if db.Migrator().HasColumn(&DevicePO{}, "ping_rtt_ms") {
		var avg *float64
		if err := db.Model(&DevicePO{}).Where("managed = ? AND status = ? AND ping_rtt_ms > 0", true, biz.StatusOnline).Select("avg(ping_rtt_ms)").Scan(&avg).Error; err == nil && avg != nil {
			out.DevicesAvgPingMs = *avg
		}
	}
	return out, nil
}
