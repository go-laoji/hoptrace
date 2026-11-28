package data

import (
	"context"
	"errors"
	"testing"
	"time"

	"hoptrace/internal/biz"
	"hoptrace/internal/conf"
)

func TestRackLifecycleAndScene(t *testing.T) {
	d, cleanup, err := NewData(&conf.Data{
		Database: &conf.Data_Database{
			Driver:      "sqlite",
			Source:      ":memory:",
			AutoMigrate: true,
		},
	}, &conf.Security{SecretKey: "test-secret"})
	if err != nil {
		t.Fatalf("NewData: %v", err)
	}
	defer cleanup()

	ctx := context.Background()
	siteUC := biz.NewSiteUsecase(NewSiteRepo(d))
	devRepo := NewDeviceRepo(d)
	epRepo := NewEndpointRepo(d)
	rackUC := biz.NewRackUsecase(NewRackRepo(d), devRepo, epRepo, NewSiteRepo(d))

	site, err := siteUC.Create(ctx, &biz.Site{Name: "核心机房A", Code: "DC-A", Type: biz.SiteTypeDatacenter})
	if err != nil {
		t.Fatalf("create site: %v", err)
	}

	r1, err := rackUC.Create(ctx, &biz.Rack{
		SiteID: site.ID, Name: "A1排01号机柜", Code: "A1-01", Row: 1, Col: 1, UHeight: 42,
	})
	if err != nil {
		t.Fatalf("create rack1: %v", err)
	}
	if r1.FreeU != 42 || r1.SiteName != "核心机房A" {
		t.Fatalf("unexpected rack1 stats: %+v", r1)
	}

	r2, err := rackUC.Create(ctx, &biz.Rack{
		SiteID: site.ID, Name: "A1排02号机柜", Code: "A1-02", Row: 1, Col: 2, UHeight: 42,
	})
	if err != nil {
		t.Fatalf("create rack2: %v", err)
	}

	// 重复编码校验
	if _, err := rackUC.Create(ctx, &biz.Rack{SiteID: site.ID, Name: "dup", Code: "A1-01"}); !errors.Is(err, biz.ErrRackAlreadyExists) {
		t.Fatalf("expected ErrRackAlreadyExists, got %v", err)
	}

	// 创建设备并上架
	d1, err := devRepo.Create(ctx, &biz.Device{Name: "Core-SW-1", MgmtIP: "10.0.0.1", Family: biz.FamilySwitch, Status: biz.StatusOnline})
	if err != nil {
		t.Fatalf("create d1: %v", err)
	}
	d2, err := devRepo.Create(ctx, &biz.Device{Name: "Agg-SW-1", MgmtIP: "10.0.0.2", Family: biz.FamilySwitch, Status: biz.StatusOnline})
	if err != nil {
		t.Fatalf("create d2: %v", err)
	}
	d3, err := devRepo.Create(ctx, &biz.Device{Name: "FW-Edge-1", MgmtIP: "10.0.0.3", Family: biz.FamilyFirewall, Status: biz.StatusOnline})
	if err != nil {
		t.Fatalf("create d3: %v", err)
	}

	if _, err := rackUC.MountDevice(ctx, r1.ID, d1.ID, 38, 2, "front"); err != nil {
		t.Fatalf("mount d1: %v", err)
	}
	// U 位冲突 (39 已被 d1 38..39 占用)
	if _, err := rackUC.MountDevice(ctx, r1.ID, d2.ID, 39, 1, "front"); !errors.Is(err, biz.ErrRackUConflict) {
		t.Fatalf("expected ErrRackUConflict, got %v", err)
	}
	// 越界校验
	if _, err := rackUC.MountDevice(ctx, r1.ID, d2.ID, 42, 2, "front"); !errors.Is(err, biz.ErrRackInvalid) {
		t.Fatalf("expected ErrRackInvalid, got %v", err)
	}
	if _, err := rackUC.MountDevice(ctx, r1.ID, d2.ID, 34, 1, "front"); err != nil {
		t.Fatalf("mount d2: %v", err)
	}
	if _, err := rackUC.MountDevice(ctx, r2.ID, d3.ID, 40, 2, "front"); err != nil {
		t.Fatalf("mount d3: %v", err)
	}

	// 已上架机柜禁止删除
	if err := rackUC.Delete(ctx, r1.ID); !errors.Is(err, biz.ErrRackInUse) {
		t.Fatalf("expected ErrRackInUse, got %v", err)
	}

	// 插入两条物理链路：一条机柜内链路 (d1 <-> d2)，一条跨机柜链路 (d1 <-> d3)
	now := time.Now()
	d.db.Create(&LinkPO{
		Key: "d1-d2", ADeviceID: d1.ID, AIfIndex: 1, AIfName: "GE1/0/1",
		BDeviceID: d2.ID, BIfIndex: 1, BIfName: "GE1/0/48", Kind: "lldp", Status: biz.LinkUp,
		FirstSeen: now, LastSeen: now,
	})
	d.db.Create(&LinkPO{
		Key: "d1-d3", ADeviceID: d1.ID, AIfIndex: 2, AIfName: "XGE1/0/1",
		BDeviceID: d3.ID, BIfIndex: 1, BIfName: "Eth0/1", Kind: "lldp", Status: biz.LinkUp,
		FirstSeen: now, LastSeen: now,
	})

	scene, err := rackUC.GetScene(ctx, site.ID, 0)
	if err != nil {
		t.Fatalf("GetScene: %v", err)
	}
	if len(scene.Racks) != 2 || len(scene.Devices) != 3 || len(scene.Links) != 2 {
		t.Fatalf("unexpected scene counts: racks=%d devices=%d links=%d", len(scene.Racks), len(scene.Devices), len(scene.Links))
	}
	if scene.Racks[0].UsedU != 3 || scene.Racks[0].FreeU != 39 {
		t.Fatalf("unexpected r1 usage: used=%d free=%d", scene.Racks[0].UsedU, scene.Racks[0].FreeU)
	}

	// 测试服务器终端上架、与网络设备 U 位冲突检测及场景自动合成接入链路
	epPO := &EndpointPO{
		MAC: "aa:bb:cc:dd:ee:01", IP: "10.0.1.10", Name: "DB-Server-01",
		Type: biz.TypeServer, Status: biz.EndpointOnline,
		DeviceID: d1.ID, IfIndex: 10, IfName: "GigabitEthernet0/0/10",
		FirstSeen: now, LastSeen: now,
	}
	d.db.Create(epPO)
	// 与 d1 (38..39) 冲突
	if _, err := rackUC.MountEndpoint(ctx, r1.ID, epPO.ID, 38, 2, "front"); !errors.Is(err, biz.ErrRackUConflict) {
		t.Fatalf("expected ErrRackUConflict for endpoint, got %v", err)
	}
	if _, err := rackUC.MountEndpoint(ctx, r1.ID, epPO.ID, 10, 2, "front"); err != nil {
		t.Fatalf("mount endpoint: %v", err)
	}
	scene2, err := rackUC.GetScene(ctx, site.ID, 0)
	if err != nil {
		t.Fatalf("GetScene after endpoint mount: %v", err)
	}
	if len(scene2.Endpoints) != 1 || len(scene2.Links) != 3 {
		t.Fatalf("expected 1 mounted endpoint & 3 links, got endpoints=%d links=%d", len(scene2.Endpoints), len(scene2.Links))
	}
	if err := rackUC.UnmountEndpoint(ctx, r1.ID, epPO.ID); err != nil {
		t.Fatalf("unmount endpoint: %v", err)
	}

	// 下架并删除
	if err := rackUC.UnmountDevice(ctx, r2.ID, d3.ID); err != nil {
		t.Fatalf("unmount d3: %v", err)
	}
	if err := rackUC.Delete(ctx, r2.ID); err != nil {
		t.Fatalf("delete r2: %v", err)
	}
}
