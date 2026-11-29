package data

import (
	"context"
	"errors"
	"testing"

	"hoptrace/internal/biz"
	"hoptrace/internal/conf"
)

func TestSiteLifecycleAndDeviceAssignment(t *testing.T) {
	ctx := context.Background()
	d, cleanup, err := NewData(&conf.Data{
		Database: &conf.Data_Database{Driver: "sqlite", Source: ":memory:", AutoMigrate: true},
	}, &conf.Security{SecretKey: "test-secret"})
	if err != nil {
		t.Fatalf("NewData: %v", err)
	}
	defer cleanup()

	siteRepo := NewSiteRepo(d)
	siteUC := biz.NewSiteUsecase(siteRepo)
	devRepo := NewDeviceRepo(d)

	dc, err := siteUC.Create(ctx, &biz.Site{
		Name:    "总部核心机房",
		Code:    "HQ-DC1",
		Type:    biz.SiteTypeDatacenter,
		Address: "A座3层机房",
		Contact: "张三",
		CIDRs:   []string{"192.168.140.0/24"},
	})
	if err != nil {
		t.Fatalf("Create site: %v", err)
	}
	if dc.ID == 0 || dc.Type != biz.SiteTypeDatacenter {
		t.Fatalf("unexpected site: %+v", dc)
	}

	// 同名校验
	if _, err := siteUC.Create(ctx, &biz.Site{Name: "总部核心机房"}); !errors.Is(err, biz.ErrSiteAlreadyExists) {
		t.Fatalf("expected ErrSiteAlreadyExists, got %v", err)
	}

	dev, err := devRepo.Create(ctx, &biz.Device{
		Name:    "hx-01",
		MgmtIP:  "192.168.140.254",
		Managed: true,
		Status:  biz.StatusOnline,
	})
	if err != nil {
		t.Fatalf("Create device: %v", err)
	}

	if err := siteUC.AssignDevices(ctx, dc.ID, []uint{dev.ID}); err != nil {
		t.Fatalf("AssignDevices: %v", err)
	}

	got, err := siteUC.Get(ctx, dc.ID)
	if err != nil {
		t.Fatalf("Get site: %v", err)
	}
	if got.DeviceCount != 1 || got.OnlineDeviceCount != 1 {
		t.Fatalf("expected 1/1 devices, got %d/%d", got.DeviceCount, got.OnlineDeviceCount)
	}

	// 仍有关联设备时禁止删除
	if err := siteUC.Delete(ctx, dc.ID); !errors.Is(err, biz.ErrSiteInUse) {
		t.Fatalf("expected ErrSiteInUse, got %v", err)
	}

	// 站点改名后自动同步到设备
	renamed, err := siteUC.Update(ctx, &biz.Site{
		ID:      dc.ID,
		Name:    "总部一号机房",
		Code:    "HQ-DC1",
		Type:    biz.SiteTypeDatacenter,
		Address: "A座3层机房",
	})
	if err != nil {
		t.Fatalf("Update site: %v", err)
	}
	if renamed.DeviceCount != 1 {
		t.Fatalf("expected device count preserved after rename, got %d", renamed.DeviceCount)
	}

	filtered, total, err := devRepo.List(ctx, biz.DeviceFilter{Site: "总部一号机房"}, 1, 20)
	if err != nil || total != 1 || len(filtered) != 1 || filtered[0].Site != "总部一号机房" {
		t.Fatalf("expected 1 device in renamed site, got total=%d len=%d err=%v", total, len(filtered), err)
	}

	// 解绑后再删除
	if err := siteUC.AssignDevices(ctx, 0, []uint{dev.ID}); err != nil {
		t.Fatalf("Unassign devices: %v", err)
	}
	if err := siteUC.Delete(ctx, dc.ID); err != nil {
		t.Fatalf("Delete site: %v", err)
	}
}

func TestSiteAutoAssignByCIDRs(t *testing.T) {
	ctx := context.Background()
	d, cleanup, err := NewData(&conf.Data{
		Database: &conf.Data_Database{Driver: "sqlite", Source: ":memory:", AutoMigrate: true},
	}, &conf.Security{SecretKey: "test-secret"})
	if err != nil {
		t.Fatalf("NewData: %v", err)
	}
	defer cleanup()

	siteUC := biz.NewSiteUsecase(NewSiteRepo(d))
	devRepo := NewDeviceRepo(d)

	d1, _ := devRepo.Create(ctx, &biz.Device{Name: "sw-a", MgmtIP: "10.10.1.10", Managed: true, Status: biz.StatusOnline})
	d2, _ := devRepo.Create(ctx, &biz.Device{Name: "sw-b", MgmtIP: "10.10.2.10", Managed: true, Status: biz.StatusOnline})
	d.db.Create(&EndpointPO{MAC: "aa:bb:cc:00:00:01", IP: "10.10.1.50", Status: biz.EndpointOnline, DeviceID: d1.ID})
	d.db.Create(&EndpointPO{MAC: "aa:bb:cc:00:00:02", IP: "10.10.2.50", Status: biz.EndpointOnline, DeviceID: d2.ID})

	// 新建时设置了 10.10.1.0/24，自动划入 d1 与 10.10.1.50
	s1, err := siteUC.Create(ctx, &biz.Site{
		Name:  "机房A",
		Type:  biz.SiteTypeDatacenter,
		CIDRs: []string{"10.10.1.0/24", "invalid-cidr"},
	})
	if err != nil {
		t.Fatalf("Create site: %v", err)
	}
	if s1.DeviceCount != 1 || s1.EndpointCount != 1 {
		t.Fatalf("expected 1 device & 1 endpoint auto-assigned on create, got dev=%d ep=%d", s1.DeviceCount, s1.EndpointCount)
	}

	// 编辑时新增 10.10.2.0/24，自动把 d2 与 10.10.2.50 也划入
	s1Updated, err := siteUC.Update(ctx, &biz.Site{
		ID:    s1.ID,
		Name:  "机房A",
		Type:  biz.SiteTypeDatacenter,
		CIDRs: []string{"10.10.1.0/24", "10.10.2.0/24"},
	})
	if err != nil {
		t.Fatalf("Update site: %v", err)
	}
	if s1Updated.DeviceCount != 2 || s1Updated.EndpointCount != 2 {
		t.Fatalf("expected 2 devices & 2 endpoints auto-assigned on update, got dev=%d ep=%d", s1Updated.DeviceCount, s1Updated.EndpointCount)
	}
}
