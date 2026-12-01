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

func (r *systemRepo) LatestScheduledBackupAt(ctx context.Context) (time.Time, error) {
	var po ConfigBackupPO
	err := r.data.db.WithContext(ctx).
		Where("trigger = ?", "scheduled").
		Order("created_at desc").
		First(&po).Error
	if err != nil {
		return time.Time{}, nil
	}
	return po.CreatedAt, nil
}

func (r *systemRepo) PruneHistory(ctx context.Context, opts biz.PruneOptions) (int64, error) {
	retDays := opts.RetentionDays
	if retDays <= 0 {
		retDays = 30
	}
	metricDays := opts.MetricRetentionDays
	if metricDays <= 0 {
		metricDays = 7
	}
	maxBackups := opts.MaxBackupsPerDevice
	if maxBackups <= 0 {
		maxBackups = 30
	}

	db := r.data.db.WithContext(ctx)
	now := time.Now()
	metricCutoff := now.Add(-time.Duration(metricDays) * 24 * time.Hour)
	eventCutoff := now.Add(-time.Duration(retDays) * 24 * time.Hour)

	var deleted int64
	addRows := func(tx *struct{ RowsAffected int64 }) {
		if tx != nil && tx.RowsAffected > 0 {
			deleted += tx.RowsAffected
		}
	}

	if res := db.Where("at < ?", metricCutoff).Delete(&InterfaceMetricPO{}); res.Error == nil {
		deleted += res.RowsAffected
	}
	if res := db.Where("at < ?", metricCutoff).Delete(&DeviceMetricPO{}); res.Error == nil {
		deleted += res.RowsAffected
	}
	if res := db.Where("received_at < ?", eventCutoff).Delete(&SyslogPO{}); res.Error == nil {
		deleted += res.RowsAffected
	}
	if res := db.Where("at < ?", eventCutoff).Delete(&EndpointEventPO{}); res.Error == nil {
		deleted += res.RowsAffected
	}
	if res := db.Where("until IS NOT NULL AND until < ?", eventCutoff).Delete(&EndpointLocationPO{}); res.Error == nil {
		deleted += res.RowsAffected
	}
	if res := db.Where("status = ? AND updated_at < ?", "resolved", eventCutoff).Delete(&AlertPO{}); res.Error == nil {
		deleted += res.RowsAffected
	}
	if res := db.Where("created_at < ?", eventCutoff).Delete(&AuditLogPO{}); res.Error == nil {
		deleted += res.RowsAffected
	}
	if res := db.Where("status <> ? AND started_at < ?", "running", eventCutoff).Delete(&DiscoveryJobPO{}); res.Error == nil {
		deleted += res.RowsAffected
	}
	_ = addRows

	// 每台设备仅保留最近 maxBackups 份运行配置快照
	var devIDs []uint
	if err := db.Model(&ConfigBackupPO{}).Distinct("device_id").Pluck("device_id", &devIDs).Error; err == nil {
		for _, devID := range devIDs {
			var keepIDs []uint
			if err := db.Model(&ConfigBackupPO{}).
				Where("device_id = ?", devID).
				Order("id desc").
				Limit(maxBackups).
				Pluck("id", &keepIDs).Error; err == nil && len(keepIDs) == maxBackups {
				res := db.Where("device_id = ? AND id NOT IN ?", devID, keepIDs).Delete(&ConfigBackupPO{})
				if res.Error == nil {
					deleted += res.RowsAffected
				}
			}
		}
	}
	return deleted, nil
}
