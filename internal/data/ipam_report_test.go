package data

import (
	"context"
	"strings"
	"testing"

	"hoptrace/internal/biz"
	"hoptrace/internal/conf"
)

func TestIpamReportAndTopologySnapshot(t *testing.T) {
	d, cleanup, err := NewData(&conf.Data{
		Database: &conf.Data_Database{Driver: "sqlite", Source: ":memory:", AutoMigrate: true},
	}, &conf.Security{})
	if err != nil {
		t.Fatalf("NewData: %v", err)
	}
	defer cleanup()

	ctx := context.Background()
	devRepo := NewDeviceRepo(d)
	topoRepo := NewTopologyRepo(d)
	epRepo := NewEndpointRepo(d)
	alertRepo := NewAlertRepo(d)
	backupRepo := NewBackupRepo(d)
	ipamRepo := NewIpamRepo(d)
	reportRepo := NewReportRepo(d)
	statsRepo := NewStatsRepo(d)

	d1, err := devRepo.Create(ctx, &biz.Device{Name: "SW-Core", MgmtIP: "10.20.0.1", Managed: true, Status: biz.StatusOnline, Role: biz.RoleCore, Site: "HQ", ChassisMAC: "aa:bb:cc:00:00:01"})
	if err != nil {
		t.Fatalf("Create d1: %v", err)
	}
	d2, err := devRepo.Create(ctx, &biz.Device{Name: "SW-Acc", MgmtIP: "10.20.0.2", Managed: true, Status: biz.StatusOnline, Role: biz.RoleAccess, Site: "HQ", ChassisMAC: "aa:bb:cc:00:00:02"})
	if err != nil {
		t.Fatalf("Create d2: %v", err)
	}

	// 1. Topology manual link + per-site layout + snapshot diff
	topoUC := biz.NewTopologyUsecase(devRepo, topoRepo, epRepo, nil, biz.Options{})
	if err := topoUC.SaveLayout(ctx, "HQ", []biz.NodePos{{DeviceID: d1.ID, X: 100, Y: 200}}); err != nil {
		t.Fatalf("SaveLayout site: %v", err)
	}
	snap1, err := topoUC.CreateSnapshot(ctx, "baseline", "HQ", "admin")
	if err != nil || snap1.NodeCount != 2 || snap1.LinkCount != 0 {
		t.Fatalf("CreateSnapshot 1: err=%v snap=%+v", err, snap1)
	}
	ml, err := topoUC.CreateManualLink(ctx, &biz.Link{ADeviceID: d1.ID, AIfName: "GE0/0/1", BDeviceID: d2.ID, BIfName: "GE0/0/24", Kind: "fiber", Note: "dark fiber"})
	if err != nil || !ml.Manual {
		t.Fatalf("CreateManualLink: err=%v ml=%+v", err, ml)
	}
	diff, err := topoUC.DiffSnapshots(ctx, snap1.ID, 0, "HQ")
	if err != nil || diff.AddedLinks != 1 {
		t.Fatalf("DiffSnapshots: err=%v diff=%+v", err, diff)
	}

	// 2. IPAM managed /23 subnet, reservation, binding violation, history & simulated ping scan
	ipamUC := biz.NewIpamUsecase(ipamRepo, devRepo, epRepo, biz.Options{Simulate: true})
	sub, err := ipamUC.SaveSubnet(ctx, &biz.ManagedSubnet{CIDR: "10.20.0.0/23", Name: "HQ-Prod", VLAN: 20, Site: "HQ", Gateway: "10.20.0.1"})
	if err != nil || !sub.Managed || sub.TotalHosts != 510 {
		t.Fatalf("SaveSubnet: err=%v sub=%+v", err, sub)
	}
	if _, err := ipamUC.SaveReservation(ctx, &biz.IPReservation{CIDR: "10.20.0.0/23", IP: "10.20.0.1", Kind: "gateway", Hostname: "gw-hq"}); err != nil {
		t.Fatalf("SaveReservation: %v", err)
	}
	scanRes, err := ipamUC.ScanSubnet(ctx, "10.20.0.0/23")
	if err != nil || scanRes.Alive < 2 || len(scanRes.NewlySeenIPs) == 0 {
		t.Fatalf("ScanSubnet: err=%v res=%+v", err, scanRes)
	}
	detail, err := ipamUC.GetSubnetDetail(ctx, "10.20.0.0/23")
	if err != nil || len(detail.Leases) == 0 || !detail.Leases[0].Reserved {
		t.Fatalf("GetSubnetDetail: err=%v detail=%+v", err, detail)
	}

	// 3. Inspection report generation
	repUC := biz.NewReportUsecase(reportRepo, devRepo, epRepo, topoRepo, alertRepo, backupRepo, ipamUC, statsRepo)
	rep, err := repUC.Generate(ctx, "", "HQ", "instant", "admin")
	if err != nil || rep.ID == 0 || rep.DevicesTotal != 2 || !strings.Contains(rep.ContentMarkdown, "核心指标概览") {
		t.Fatalf("Generate report: err=%v rep=%+v", err, rep)
	}
}
