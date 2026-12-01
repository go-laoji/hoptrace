package biz

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// 办公区区域类型
const (
	OfficeZoneOpen   = "open_zone" // 开放工位区
	OfficeZoneRoom   = "room"      // 独立小房间
	OfficeZoneCloset = "closet"    // 楼层弱电间/配线箱
)

// OfficeZone 办公区划区/独立房间领域对象(DO)。
type OfficeZone struct {
	ID            uint
	SiteID        uint
	SiteName      string
	Name          string
	Code          string
	Kind          string
	Rows          int
	Cols          int
	PosX          float64
	PosZ          float64
	RotationDeg   float64
	WidthM        float64
	DepthM        float64
	Color         string
	Description   string
	SeatCount     int
	AssignedCount int
	CreatedAt     time.Time
}

// OfficeSeat 办公区工位绑定记录(DO)。
type OfficeSeat struct {
	ID         uint
	SiteID     uint
	ZoneID     uint
	Row        int
	Col        int
	Label      string
	EndpointID uint
	DeviceID   uint
	Remark     string
}

// OfficeScene 办公区 3D 工位与布线场景聚合结果。
type OfficeScene struct {
	Zones     []*OfficeZone
	Seats     []*OfficeSeat
	Endpoints []*Endpoint
	Devices   []*Device
}

// OfficeRepo 办公区工位仓储接口。
type OfficeRepo interface {
	ListZones(ctx context.Context, siteID uint) ([]*OfficeZone, error)
	GetZone(ctx context.Context, id uint) (*OfficeZone, error)
	CreateZone(ctx context.Context, z *OfficeZone) (*OfficeZone, error)
	UpdateZone(ctx context.Context, z *OfficeZone) (*OfficeZone, error)
	DeleteZone(ctx context.Context, id uint) error
	AssignSeat(ctx context.Context, seat *OfficeSeat, siteName string) (*OfficeSeat, error)
	ClearSeat(ctx context.Context, zoneID uint, row, col int) error
	GetScene(ctx context.Context, siteID uint) (*OfficeScene, error)
}

// OfficeUsecase 办公区工位与房间业务用例。
type OfficeUsecase struct {
	repo    OfficeRepo
	siteRep SiteRepo
	epRepo  EndpointRepo
	devRepo DeviceRepo
}

func NewOfficeUsecase(repo OfficeRepo, siteRepo SiteRepo, epRepo EndpointRepo, devRepo DeviceRepo) *OfficeUsecase {
	return &OfficeUsecase{repo: repo, siteRep: siteRepo, epRepo: epRepo, devRepo: devRepo}
}

func normalizeOfficeZoneKind(k string) string {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case OfficeZoneRoom:
		return OfficeZoneRoom
	case OfficeZoneCloset:
		return OfficeZoneCloset
	default:
		return OfficeZoneOpen
	}
}

func defaultZoneColor(kind string) string {
	switch kind {
	case OfficeZoneRoom:
		return "#8b5cf6"
	case OfficeZoneCloset:
		return "#0284c7"
	default:
		return "#3b82f6"
	}
}

func (uc *OfficeUsecase) ListZones(ctx context.Context, siteID uint) ([]*OfficeZone, error) {
	items, err := uc.repo.ListZones(ctx, siteID)
	if err != nil {
		return nil, err
	}
	if _, restricted := AllowedSitesFromContext(ctx); !restricted {
		return items, nil
	}
	out := make([]*OfficeZone, 0, len(items))
	for _, z := range items {
		if SiteAllowed(ctx, z.SiteName) {
			out = append(out, z)
		}
	}
	return out, nil
}

func (uc *OfficeUsecase) CreateZone(ctx context.Context, z *OfficeZone) (*OfficeZone, error) {
	z.Name = strings.TrimSpace(z.Name)
	z.Code = strings.TrimSpace(z.Code)
	if z.SiteID == 0 || z.Name == "" {
		return nil, ErrSiteInvalid
	}
	st, err := uc.siteRep.Get(ctx, z.SiteID)
	if err != nil {
		return nil, err
	}
	if st.Type == SiteTypeDatacenter {
		return nil, ErrSiteInvalid
	}
	z.Kind = normalizeOfficeZoneKind(z.Kind)
	if z.Rows <= 0 {
		z.Rows = 1
	}
	if z.Cols <= 0 {
		z.Cols = 1
	}
	if z.Rows > 20 || z.Cols > 20 {
		return nil, ErrSiteInvalid
	}
	if z.Kind == OfficeZoneCloset {
		z.Rows, z.Cols = 1, 1
	}
	if strings.TrimSpace(z.Color) == "" {
		z.Color = defaultZoneColor(z.Kind)
	}
	z.Description = strings.TrimSpace(z.Description)
	return uc.repo.CreateZone(ctx, z)
}

func (uc *OfficeUsecase) UpdateZone(ctx context.Context, z *OfficeZone) (*OfficeZone, error) {
	cur, err := uc.repo.GetZone(ctx, z.ID)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(z.Name)
	if name == "" {
		return nil, ErrSiteInvalid
	}
	kind := normalizeOfficeZoneKind(z.Kind)
	rows := z.Rows
	if rows <= 0 {
		rows = cur.Rows
	}
	cols := z.Cols
	if cols <= 0 {
		cols = cur.Cols
	}
	if rows > 20 || cols > 20 {
		return nil, ErrSiteInvalid
	}
	if kind == OfficeZoneCloset {
		rows, cols = 1, 1
	}
	cur.Name = name
	cur.Code = strings.TrimSpace(z.Code)
	cur.Kind = kind
	cur.Rows = rows
	cur.Cols = cols
	cur.PosX = z.PosX
	cur.PosZ = z.PosZ
	cur.RotationDeg = z.RotationDeg
	cur.WidthM = z.WidthM
	cur.DepthM = z.DepthM
	if strings.TrimSpace(z.Color) != "" {
		cur.Color = strings.TrimSpace(z.Color)
	}
	cur.Description = strings.TrimSpace(z.Description)
	return uc.repo.UpdateZone(ctx, cur)
}

func (uc *OfficeUsecase) DeleteZone(ctx context.Context, id uint) error {
	if _, err := uc.repo.GetZone(ctx, id); err != nil {
		return err
	}
	return uc.repo.DeleteZone(ctx, id)
}

func (uc *OfficeUsecase) AssignSeat(ctx context.Context, seat *OfficeSeat) (*OfficeSeat, error) {
	if seat.ZoneID == 0 {
		return nil, ErrSiteInvalid
	}
	zone, err := uc.repo.GetZone(ctx, seat.ZoneID)
	if err != nil {
		return nil, err
	}
	if seat.Row < 1 || seat.Row > zone.Rows || seat.Col < 1 || seat.Col > zone.Cols {
		return nil, ErrSiteInvalid
	}
	if seat.EndpointID > 0 {
		if _, err := uc.epRepo.Get(ctx, seat.EndpointID); err != nil {
			return nil, err
		}
	}
	if seat.DeviceID > 0 {
		if _, err := uc.devRepo.Get(ctx, seat.DeviceID); err != nil {
			return nil, err
		}
	}
	seat.SiteID = zone.SiteID
	seat.Label = strings.TrimSpace(seat.Label)
	if seat.Label == "" {
		prefix := zone.Code
		if prefix == "" {
			prefix = fmt.Sprintf("Z%d", zone.ID)
		}
		seat.Label = fmt.Sprintf("%s-%d-%02d", prefix, seat.Row, seat.Col)
	}
	seat.Remark = strings.TrimSpace(seat.Remark)
	return uc.repo.AssignSeat(ctx, seat, zone.SiteName)
}

func (uc *OfficeUsecase) ClearSeat(ctx context.Context, zoneID uint, row, col int) error {
	if _, err := uc.repo.GetZone(ctx, zoneID); err != nil {
		return err
	}
	return uc.repo.ClearSeat(ctx, zoneID, row, col)
}

func (uc *OfficeUsecase) GetScene(ctx context.Context, siteID uint) (*OfficeScene, error) {
	return uc.repo.GetScene(ctx, siteID)
}
