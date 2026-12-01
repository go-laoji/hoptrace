package biz

import (
	"context"
	"strings"
	"time"
)

// 机柜状态与安装方向
const (
	RackStatusNormal  = "normal"
	RackStatusWarning = "warning"
	RackStatusOffline = "offline"

	RackSideFront = "front"
	RackSideRear  = "rear"
)

// Rack 机柜领域对象(DO)。
type Rack struct {
	ID                uint
	SiteID            uint
	SiteName          string
	Name              string
	Code              string
	Row               int
	Col               int
	UHeight           int
	WidthMm           int
	DepthMm           int
	MaxPowerW         int
	Status            string
	Description       string
	UsedU             int
	FreeU             int
	DeviceCount       int
	OnlineDeviceCount int
	CreatedAt         time.Time
}

// RackFilter 机柜查询条件。
type RackFilter struct {
	SiteID  uint
	Keyword string
	Status  string
}

// RackLink 机柜 3D 场景中的设备连接。
type RackLink struct {
	ID          uint
	Key         string
	ADeviceID   uint
	ADeviceName string
	ARackID     uint
	AIfName     string
	BDeviceID   uint
	BDeviceName string
	BRackID     uint
	BIfName     string
	Kind        string
	Status      string
	Members     []string
	AIsEndpoint bool
	BIsEndpoint bool
}

// RackScene 3D 机柜可视化场景聚合结果。
type RackScene struct {
	Racks      []*Rack
	Devices    []*Device
	Links      []*RackLink
	Interfaces []*Interface
	Endpoints  []*Endpoint
}

// RackRepo 机柜仓储接口。
type RackRepo interface {
	List(ctx context.Context, f RackFilter) ([]*Rack, error)
	Get(ctx context.Context, id uint) (*Rack, error)
	FindByCode(ctx context.Context, code string) (*Rack, error)
	Create(ctx context.Context, r *Rack) (*Rack, error)
	Update(ctx context.Context, r *Rack) (*Rack, error)
	Delete(ctx context.Context, id uint) error
	ListMountedDevices(ctx context.Context, rackID uint) ([]*Device, error)
	ListMountedEndpoints(ctx context.Context, rackID uint) ([]*Endpoint, error)
	MountDevice(ctx context.Context, rackID, deviceID uint, uStart, uHeight int, side, siteName string) (*Device, error)
	UnmountDevice(ctx context.Context, rackID, deviceID uint) error
	MountEndpoint(ctx context.Context, rackID, endpointID uint, uStart, uHeight int, side string) (*Endpoint, error)
	UnmountEndpoint(ctx context.Context, rackID, endpointID uint) error
	GetScene(ctx context.Context, siteID, rackID uint) (*RackScene, error)
}

// RackUsecase 机柜业务用例。
type RackUsecase struct {
	repo    RackRepo
	devRepo DeviceRepo
	epRepo  EndpointRepo
	siteRep SiteRepo
}

func NewRackUsecase(repo RackRepo, devRepo DeviceRepo, epRepo EndpointRepo, siteRepo SiteRepo) *RackUsecase {
	return &RackUsecase{repo: repo, devRepo: devRepo, epRepo: epRepo, siteRep: siteRepo}
}

func normalizeRackStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case RackStatusNormal, RackStatusWarning, RackStatusOffline:
		return strings.ToLower(strings.TrimSpace(s))
	default:
		return RackStatusNormal
	}
}

func normalizeRackSide(s string) string {
	if strings.EqualFold(strings.TrimSpace(s), RackSideRear) {
		return RackSideRear
	}
	return RackSideFront
}

func (uc *RackUsecase) List(ctx context.Context, f RackFilter) ([]*Rack, error) {
	items, err := uc.repo.List(ctx, f)
	if err != nil {
		return nil, err
	}
	if _, restricted := AllowedSitesFromContext(ctx); !restricted {
		return items, nil
	}
	out := make([]*Rack, 0, len(items))
	for _, r := range items {
		if SiteAllowed(ctx, r.SiteName) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (uc *RackUsecase) Get(ctx context.Context, id uint) (*Rack, error) {
	r, err := uc.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := CheckSiteAccess(ctx, r.SiteName); err != nil {
		return nil, err
	}
	return r, nil
}

func (uc *RackUsecase) Create(ctx context.Context, r *Rack) (*Rack, error) {
	r.Name = strings.TrimSpace(r.Name)
	r.Code = strings.TrimSpace(r.Code)
	if r.Name == "" {
		return nil, ErrRackInvalid
	}
	if r.Code != "" {
		if exist, err := uc.repo.FindByCode(ctx, r.Code); err != nil {
			return nil, err
		} else if exist != nil {
			return nil, ErrRackAlreadyExists
		}
	}
	if r.SiteID > 0 {
		st, err := uc.siteRep.Get(ctx, r.SiteID)
		if err != nil {
			return nil, err
		}
		if st.Type == SiteTypeOffice {
			return nil, ErrRackInvalid
		}
	}
	if r.UHeight <= 0 {
		r.UHeight = 42
	}
	if r.UHeight > 60 {
		return nil, ErrRackInvalid
	}
	if r.Row <= 0 {
		r.Row = 1
	}
	if r.Col <= 0 {
		r.Col = 1
	}
	if r.WidthMm <= 0 {
		r.WidthMm = 600
	}
	if r.DepthMm <= 0 {
		r.DepthMm = 1000
	}
	if r.MaxPowerW < 0 {
		r.MaxPowerW = 0
	}
	r.Status = normalizeRackStatus(r.Status)
	r.Description = strings.TrimSpace(r.Description)
	return uc.repo.Create(ctx, r)
}

func (uc *RackUsecase) Update(ctx context.Context, r *Rack) (*Rack, error) {
	cur, err := uc.repo.Get(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(r.Name)
	if name == "" {
		return nil, ErrRackInvalid
	}
	code := strings.TrimSpace(r.Code)
	if code != "" && code != cur.Code {
		if exist, err := uc.repo.FindByCode(ctx, code); err != nil {
			return nil, err
		} else if exist != nil && exist.ID != cur.ID {
			return nil, ErrRackAlreadyExists
		}
	}
	if r.SiteID > 0 && r.SiteID != cur.SiteID {
		st, err := uc.siteRep.Get(ctx, r.SiteID)
		if err != nil {
			return nil, err
		}
		if st.Type == SiteTypeOffice {
			return nil, ErrRackInvalid
		}
	}
	uHeight := r.UHeight
	if uHeight <= 0 {
		uHeight = cur.UHeight
	}
	if uHeight > 60 {
		return nil, ErrRackInvalid
	}
	// 缩小总 U 数时不能裁剪掉已上架设备或终端
	if uHeight < cur.UHeight {
		mounted, err := uc.repo.ListMountedDevices(ctx, cur.ID)
		if err != nil {
			return nil, err
		}
		for _, d := range mounted {
			h := d.RackUHeight
			if h <= 0 {
				h = 1
			}
			if d.RackUStart+h-1 > uHeight {
				return nil, ErrRackUConflict
			}
		}
		mountedEps, err := uc.repo.ListMountedEndpoints(ctx, cur.ID)
		if err != nil {
			return nil, err
		}
		for _, e := range mountedEps {
			h := e.RackUHeight
			if h <= 0 {
				h = 1
			}
			if e.RackUStart+h-1 > uHeight {
				return nil, ErrRackUConflict
			}
		}
	}

	cur.SiteID = r.SiteID
	cur.Name = name
	cur.Code = code
	if r.Row > 0 {
		cur.Row = r.Row
	}
	if r.Col > 0 {
		cur.Col = r.Col
	}
	cur.UHeight = uHeight
	if r.WidthMm > 0 {
		cur.WidthMm = r.WidthMm
	}
	if r.DepthMm > 0 {
		cur.DepthMm = r.DepthMm
	}
	if r.MaxPowerW >= 0 {
		cur.MaxPowerW = r.MaxPowerW
	}
	if strings.TrimSpace(r.Status) != "" {
		cur.Status = normalizeRackStatus(r.Status)
	}
	cur.Description = strings.TrimSpace(r.Description)
	return uc.repo.Update(ctx, cur)
}

func (uc *RackUsecase) Delete(ctx context.Context, id uint) error {
	cur, err := uc.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if cur.DeviceCount > 0 {
		return ErrRackInUse
	}
	return uc.repo.Delete(ctx, id)
}

func (uc *RackUsecase) checkUConflict(ctx context.Context, rackID uint, uStart, uHeight int, side string, skipDeviceID, skipEndpointID uint) error {
	uEnd := uStart + uHeight - 1
	side = normalizeRackSide(side)
	mountedDevs, err := uc.repo.ListMountedDevices(ctx, rackID)
	if err != nil {
		return err
	}
	for _, d := range mountedDevs {
		if skipDeviceID > 0 && d.ID == skipDeviceID {
			continue
		}
		if normalizeRackSide(d.RackSide) != side {
			continue
		}
		dh := d.RackUHeight
		if dh <= 0 {
			dh = 1
		}
		if uStart <= d.RackUStart+dh-1 && d.RackUStart <= uEnd {
			return ErrRackUConflict
		}
	}
	mountedEps, err := uc.repo.ListMountedEndpoints(ctx, rackID)
	if err != nil {
		return err
	}
	for _, e := range mountedEps {
		if skipEndpointID > 0 && e.ID == skipEndpointID {
			continue
		}
		if normalizeRackSide(e.RackSide) != side {
			continue
		}
		eh := e.RackUHeight
		if eh <= 0 {
			eh = 1
		}
		if uStart <= e.RackUStart+eh-1 && e.RackUStart <= uEnd {
			return ErrRackUConflict
		}
	}
	return nil
}

func (uc *RackUsecase) MountDevice(ctx context.Context, rackID, deviceID uint, uStart, uHeight int, side string) (*Device, error) {
	if rackID == 0 || deviceID == 0 {
		return nil, ErrRackInvalid
	}
	rack, err := uc.repo.Get(ctx, rackID)
	if err != nil {
		return nil, err
	}
	if _, err := uc.devRepo.Get(ctx, deviceID); err != nil {
		return nil, err
	}
	if uHeight <= 0 {
		uHeight = 1
	}
	if uStart < 1 || uStart+uHeight-1 > rack.UHeight {
		return nil, ErrRackInvalid
	}
	normSide := normalizeRackSide(side)
	if err := uc.checkUConflict(ctx, rackID, uStart, uHeight, normSide, deviceID, 0); err != nil {
		return nil, err
	}
	return uc.repo.MountDevice(ctx, rackID, deviceID, uStart, uHeight, normSide, rack.SiteName)
}

func (uc *RackUsecase) UnmountDevice(ctx context.Context, rackID, deviceID uint) error {
	if rackID == 0 || deviceID == 0 {
		return ErrRackInvalid
	}
	if _, err := uc.repo.Get(ctx, rackID); err != nil {
		return err
	}
	return uc.repo.UnmountDevice(ctx, rackID, deviceID)
}

func (uc *RackUsecase) MountEndpoint(ctx context.Context, rackID, endpointID uint, uStart, uHeight int, side string) (*Endpoint, error) {
	if rackID == 0 || endpointID == 0 {
		return nil, ErrRackInvalid
	}
	rack, err := uc.repo.Get(ctx, rackID)
	if err != nil {
		return nil, err
	}
	if _, err := uc.epRepo.Get(ctx, endpointID); err != nil {
		return nil, err
	}
	if uHeight <= 0 {
		uHeight = 1
	}
	if uStart < 1 || uStart+uHeight-1 > rack.UHeight {
		return nil, ErrRackInvalid
	}
	normSide := normalizeRackSide(side)
	if err := uc.checkUConflict(ctx, rackID, uStart, uHeight, normSide, 0, endpointID); err != nil {
		return nil, err
	}
	return uc.repo.MountEndpoint(ctx, rackID, endpointID, uStart, uHeight, normSide)
}

func (uc *RackUsecase) UnmountEndpoint(ctx context.Context, rackID, endpointID uint) error {
	if rackID == 0 || endpointID == 0 {
		return ErrRackInvalid
	}
	if _, err := uc.repo.Get(ctx, rackID); err != nil {
		return err
	}
	return uc.repo.UnmountEndpoint(ctx, rackID, endpointID)
}

func (uc *RackUsecase) GetScene(ctx context.Context, siteID, rackID uint) (*RackScene, error) {
	return uc.repo.GetScene(ctx, siteID, rackID)
}
