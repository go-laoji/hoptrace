package data

import (
	"context"
	"errors"
	"testing"
	"time"

	"hoptrace/internal/biz"
	"hoptrace/internal/conf"
)

func TestOfficeZonesSeatsAndRackGuard(t *testing.T) {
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
	epRepo := NewEndpointRepo(d)
	rackUC := biz.NewRackUsecase(NewRackRepo(d), devRepo, epRepo, siteRepo)
	officeUC := biz.NewOfficeUsecase(NewOfficeRepo(d), siteRepo, epRepo, devRepo)

	office, err := siteUC.Create(ctx, &biz.Site{Name: "3F 研发办公区", Type: biz.SiteTypeOffice})
	if err != nil {
		t.Fatalf("create office site: %v", err)
	}

	// 办公区禁止新建机柜
	if _, err := rackUC.Create(ctx, &biz.Rack{SiteID: office.ID, Name: "非法机柜"}); !errors.Is(err, biz.ErrRackInvalid) {
		t.Fatalf("expected ErrRackInvalid when creating rack in office site, got %v", err)
	}

	// 创建开放工位区 + 独立小房间
	z1, err := officeUC.CreateZone(ctx, &biz.OfficeZone{
		SiteID: office.ID, Name: "研发开放A区", Code: "A", Kind: biz.OfficeZoneOpen, Rows: 2, Cols: 3, PosX: 0, PosZ: 0,
	})
	if err != nil || z1.SeatCount != 6 {
		t.Fatalf("create open zone: %v %+v", err, z1)
	}
	z2, err := officeUC.CreateZone(ctx, &biz.OfficeZone{
		SiteID: office.ID, Name: "财务独立办公室", Code: "FIN", Kind: biz.OfficeZoneRoom, Rows: 1, Cols: 2, PosX: 6, PosZ: 0,
	})
	if err != nil || z2.Kind != biz.OfficeZoneRoom {
		t.Fatalf("create room: %v %+v", err, z2)
	}

	sw, _ := devRepo.Create(ctx, &biz.Device{Name: "3F-SW-01", MgmtIP: "10.0.0.10", Status: biz.StatusOnline})
	now := time.Now()
	ep := &EndpointPO{
		MAC: "aa:bb:cc:dd:00:01", IP: "10.10.20.11", Name: "张三-PC",
		Type: biz.TypePC, Status: biz.EndpointOnline,
		DeviceID: sw.ID, IfIndex: 12, IfName: "GigabitEthernet0/0/12",
		FirstSeen: now, LastSeen: now,
	}
	d.db.Create(ep)

	seat, err := officeUC.AssignSeat(ctx, &biz.OfficeSeat{
		ZoneID: z1.ID, Row: 1, Col: 2, EndpointID: ep.ID,
	})
	if err != nil || seat.Label != "A-1-02" {
		t.Fatalf("assign seat: %v %+v", err, seat)
	}

	scene, err := officeUC.GetScene(ctx, office.ID)
	if err != nil {
		t.Fatalf("get scene: %v", err)
	}
	if len(scene.Zones) != 2 || len(scene.Seats) != 1 || len(scene.Endpoints) != 1 || len(scene.Devices) != 1 {
		t.Fatalf("unexpected scene counts: zones=%d seats=%d eps=%d devs=%d",
			len(scene.Zones), len(scene.Seats), len(scene.Endpoints), len(scene.Devices))
	}

	if err := officeUC.ClearSeat(ctx, z1.ID, 1, 2); err != nil {
		t.Fatalf("clear seat: %v", err)
	}
}
