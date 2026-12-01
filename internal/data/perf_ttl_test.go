package data

import (
	"context"
	"math"
	"testing"
	"time"

	"hoptrace/internal/biz"
	"hoptrace/internal/conf"
)

func TestSaveSnapshotUpsertWraparoundAndTTLPruner(t *testing.T) {
	ctx := context.Background()
	d, cleanup, err := NewData(&conf.Data{
		Database: &conf.Data_Database{
			Driver:      "sqlite",
			Source:      ":memory:",
			AutoMigrate: true,
		},
	}, &conf.Security{SecretKey: "unit-test-secret"})
	if err != nil {
		t.Fatalf("NewData: %v", err)
	}
	defer cleanup()

	devRepo := NewDeviceRepo(d)
	epRepo := NewEndpointRepo(d)
	sysRepo := NewSystemRepo(d)

	dev, err := devRepo.Create(ctx, &biz.Device{
		Name: "SW-Core", MgmtIP: "10.0.0.1", Managed: true, Status: biz.StatusOnline,
		CPUUsage: 22, MemUsage: 48, Temperature: 39, PingRttMs: 1.4,
	})
	if err != nil {
		t.Fatalf("create device: %v", err)
	}

	// 1. 首次快照写入并记录接口主键
	snap1 := &biz.Snapshot{
		Interfaces: []*biz.Interface{
			{IfIndex: 1, Name: "GE0/0/1", SpeedMbps: 1000, OperStatus: "up", InOctets: math.MaxUint32 - 1000, OutOctets: 5000},
		},
	}
	if err := devRepo.SaveSnapshot(ctx, dev, snap1); err != nil {
		t.Fatalf("SaveSnapshot 1: %v", err)
	}
	ifs1, _ := devRepo.ListInterfaces(ctx, dev.ID)
	if len(ifs1) != 1 {
		t.Fatalf("expected 1 interface, got %d", len(ifs1))
	}
	firstIfID := ifs1[0].ID

	// 拨回采样时间 2 秒并模拟 32 位计数器回绕
	past := time.Now().Add(-2 * time.Second)
	_ = d.db.Model(&InterfacePO{}).Where("id = ?", firstIfID).Update("sampled_at", past).Error

	dev.CPUUsage = 35
	snap2 := &biz.Snapshot{
		Interfaces: []*biz.Interface{
			{IfIndex: 1, Name: "GE0/0/1", SpeedMbps: 1000, OperStatus: "up", InOctets: 1000, OutOctets: 9000},
		},
	}
	if err := devRepo.SaveSnapshot(ctx, dev, snap2); err != nil {
		t.Fatalf("SaveSnapshot 2: %v", err)
	}
	ifs2, _ := devRepo.ListInterfaces(ctx, dev.ID)
	if ifs2[0].ID != firstIfID {
		t.Fatalf("expected Interface ID to stay stable across polls: before=%d after=%d", firstIfID, ifs2[0].ID)
	}
	if ifs2[0].InBps <= 0 {
		t.Fatalf("expected positive InBps on 32-bit counter wraparound, got %d", ifs2[0].InBps)
	}

	// 2. 设备级历史曲线已落库
	devMetrics, err := devRepo.ListDeviceMetrics(ctx, dev.ID, 10)
	if err != nil || len(devMetrics) != 2 {
		t.Fatalf("expected 2 device metric points, got %d (err=%v)", len(devMetrics), err)
	}

	// 3. Endpoint HeartbeatOnly 批量更新验证
	now := time.Now()
	if err := epRepo.ApplyChanges(ctx, []*biz.EndpointChange{
		{Endpoint: &biz.Endpoint{MAC: "aa:bb:cc:00:00:01", DeviceID: dev.ID, IfIndex: 1, Status: biz.EndpointOnline, FirstSeen: past, LastSeen: past}, IsNew: true, LocationChanged: true},
		{Endpoint: &biz.Endpoint{MAC: "aa:bb:cc:00:00:02", DeviceID: dev.ID, IfIndex: 1, Status: biz.EndpointOnline, FirstSeen: past, LastSeen: past}, IsNew: true, LocationChanged: true},
	}, past); err != nil {
		t.Fatalf("ApplyChanges initial: %v", err)
	}
	allEps, _ := epRepo.ListAll(ctx)
	hbChanges := make([]*biz.EndpointChange, 0, len(allEps))
	for _, e := range allEps {
		hbChanges = append(hbChanges, &biz.EndpointChange{Endpoint: e, HeartbeatOnly: true})
	}
	if err := epRepo.ApplyChanges(ctx, hbChanges, now); err != nil {
		t.Fatalf("ApplyChanges heartbeat batch: %v", err)
	}

	// 4. TTL Pruner 清理过期指标与备份
	oldAt := now.Add(-10 * 24 * time.Hour)
	_ = d.db.Create(&DeviceMetricPO{DeviceID: dev.ID, At: oldAt, CPUUsage: 99}).Error
	pruned, err := sysRepo.PruneHistory(ctx, biz.PruneOptions{RetentionDays: 30, MetricRetentionDays: 7, MaxBackupsPerDevice: 5})
	if err != nil || pruned < 1 {
		t.Fatalf("expected PruneHistory to delete expired metric row, pruned=%d err=%v", pruned, err)
	}
}
