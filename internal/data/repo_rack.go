package data

import (
	"context"
	"errors"
	"strings"
	"time"

	"hoptrace/internal/biz"

	"gorm.io/gorm"
)

// RackPO 机柜持久化对象。
type RackPO struct {
	ID          uint   `gorm:"primaryKey"`
	SiteID      uint   `gorm:"index"`
	Name        string `gorm:"size:120;index"`
	Code        string `gorm:"size:64;index"`
	Row         int
	Col         int
	UHeight     int
	WidthMm     int
	DepthMm     int
	MaxPowerW   int
	Status      string `gorm:"size:20;index"`
	Description string `gorm:"size:500"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (RackPO) TableName() string { return "racks" }

func rackToPO(r *biz.Rack) *RackPO {
	return &RackPO{
		ID:          r.ID,
		SiteID:      r.SiteID,
		Name:        r.Name,
		Code:        r.Code,
		Row:         r.Row,
		Col:         r.Col,
		UHeight:     r.UHeight,
		WidthMm:     r.WidthMm,
		DepthMm:     r.DepthMm,
		MaxPowerW:   r.MaxPowerW,
		Status:      r.Status,
		Description: r.Description,
		CreatedAt:   r.CreatedAt,
	}
}

func rackToBiz(p *RackPO) *biz.Rack {
	return &biz.Rack{
		ID:          p.ID,
		SiteID:      p.SiteID,
		Name:        p.Name,
		Code:        p.Code,
		Row:         p.Row,
		Col:         p.Col,
		UHeight:     p.UHeight,
		WidthMm:     p.WidthMm,
		DepthMm:     p.DepthMm,
		MaxPowerW:   p.MaxPowerW,
		Status:      p.Status,
		Description: p.Description,
		CreatedAt:   p.CreatedAt,
	}
}

type rackRepo struct {
	data *Data
}

func NewRackRepo(d *Data) biz.RackRepo {
	return &rackRepo{data: d}
}

func (r *rackRepo) fillStats(ctx context.Context, racks []*biz.Rack) {
	if len(racks) == 0 {
		return
	}
	rackIDs := make([]uint, 0, len(racks))
	siteIDSet := map[uint]bool{}
	siteIDs := make([]uint, 0)
	for _, rk := range racks {
		rackIDs = append(rackIDs, rk.ID)
		if rk.SiteID > 0 && !siteIDSet[rk.SiteID] {
			siteIDSet[rk.SiteID] = true
			siteIDs = append(siteIDs, rk.SiteID)
		}
	}

	siteNames := map[uint]string{}
	if len(siteIDs) > 0 {
		var sites []SitePO
		_ = r.data.db.WithContext(ctx).Select("id, name").Where("id IN ?", siteIDs).Find(&sites).Error
		for _, s := range sites {
			siteNames[s.ID] = s.Name
		}
	}

	var devs []DevicePO
	_ = r.data.db.WithContext(ctx).
		Select("id, rack_id, rack_u_height, status").
		Where("rack_id IN ?", rackIDs).
		Find(&devs).Error

	var eps []EndpointPO
	_ = r.data.db.WithContext(ctx).
		Select("id, rack_id, rack_u_height, status").
		Where("rack_id IN ?", rackIDs).
		Find(&eps).Error

	devCount := map[uint]int{}
	onlineCount := map[uint]int{}
	usedU := map[uint]int{}
	for _, d := range devs {
		devCount[d.RackID]++
		if d.Status == biz.StatusOnline {
			onlineCount[d.RackID]++
		}
		h := d.RackUHeight
		if h <= 0 {
			h = 1
		}
		usedU[d.RackID] += h
	}
	for _, e := range eps {
		devCount[e.RackID]++
		if e.Status == biz.EndpointOnline {
			onlineCount[e.RackID]++
		}
		h := e.RackUHeight
		if h <= 0 {
			h = 1
		}
		usedU[e.RackID] += h
	}

	for _, rk := range racks {
		rk.SiteName = siteNames[rk.SiteID]
		rk.DeviceCount = devCount[rk.ID]
		rk.OnlineDeviceCount = onlineCount[rk.ID]
		rk.UsedU = usedU[rk.ID]
		free := rk.UHeight - rk.UsedU
		if free < 0 {
			free = 0
		}
		rk.FreeU = free
	}
}

func (r *rackRepo) List(ctx context.Context, f biz.RackFilter) ([]*biz.Rack, error) {
	q := r.data.db.WithContext(ctx).Model(&RackPO{})
	if f.SiteID > 0 {
		q = q.Where("site_id = ?", f.SiteID)
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR code LIKE ? OR description LIKE ?", like, like, like)
	}
	if st := strings.TrimSpace(f.Status); st != "" {
		q = q.Where("status = ?", st)
	}
	var pos []RackPO
	if err := q.Order("site_id asc, row asc, col asc, id asc").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.Rack, 0, len(pos))
	for i := range pos {
		out = append(out, rackToBiz(&pos[i]))
	}
	r.fillStats(ctx, out)
	return out, nil
}

func (r *rackRepo) Get(ctx context.Context, id uint) (*biz.Rack, error) {
	var po RackPO
	err := r.data.db.WithContext(ctx).First(&po, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrRackNotFound
	}
	if err != nil {
		return nil, err
	}
	out := rackToBiz(&po)
	r.fillStats(ctx, []*biz.Rack{out})
	return out, nil
}

func (r *rackRepo) FindByCode(ctx context.Context, code string) (*biz.Rack, error) {
	var po RackPO
	err := r.data.db.WithContext(ctx).Where("code = ?", code).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return rackToBiz(&po), nil
}

func (r *rackRepo) Create(ctx context.Context, rk *biz.Rack) (*biz.Rack, error) {
	po := rackToPO(rk)
	if err := r.data.db.WithContext(ctx).Create(po).Error; err != nil {
		return nil, err
	}
	out := rackToBiz(po)
	r.fillStats(ctx, []*biz.Rack{out})
	return out, nil
}

func (r *rackRepo) Update(ctx context.Context, rk *biz.Rack) (*biz.Rack, error) {
	err := r.data.db.WithContext(ctx).Model(&RackPO{}).Where("id = ?", rk.ID).Updates(map[string]any{
		"site_id":     rk.SiteID,
		"name":        rk.Name,
		"code":        rk.Code,
		"row":         rk.Row,
		"col":         rk.Col,
		"u_height":    rk.UHeight,
		"width_mm":    rk.WidthMm,
		"depth_mm":    rk.DepthMm,
		"max_power_w": rk.MaxPowerW,
		"status":      rk.Status,
		"description": rk.Description,
	}).Error
	if err != nil {
		return nil, err
	}
	return r.Get(ctx, rk.ID)
}

func (r *rackRepo) Delete(ctx context.Context, id uint) error {
	return r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var po RackPO
		if err := tx.First(&po, id).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return biz.ErrRackNotFound
			}
			return err
		}
		clear := map[string]any{"rack_id": 0, "rack_u_start": 0, "rack_u_height": 0, "rack_side": ""}
		_ = tx.Model(&DevicePO{}).Where("rack_id = ?", id).Updates(clear).Error
		_ = tx.Model(&EndpointPO{}).Where("rack_id = ?", id).Updates(clear).Error
		return tx.Delete(&RackPO{}, id).Error
	})
}

func (r *rackRepo) ListMountedDevices(ctx context.Context, rackID uint) ([]*biz.Device, error) {
	var pos []DevicePO
	if err := r.data.db.WithContext(ctx).
		Where("rack_id = ?", rackID).
		Order("rack_u_start asc, id asc").
		Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.Device, 0, len(pos))
	for i := range pos {
		out = append(out, deviceToBiz(&pos[i]))
	}
	return out, nil
}

func (r *rackRepo) MountDevice(ctx context.Context, rackID, deviceID uint, uStart, uHeight int, side, siteName string) (*biz.Device, error) {
	updates := map[string]any{
		"rack_id":       rackID,
		"rack_u_start":  uStart,
		"rack_u_height": uHeight,
		"rack_side":     side,
	}
	if siteName != "" {
		// 仅在设备未归属机房时自动同步机柜所属机房
		var cur DevicePO
		if err := r.data.db.WithContext(ctx).Select("id, site").First(&cur, deviceID).Error; err == nil && strings.TrimSpace(cur.Site) == "" {
			updates["site"] = siteName
		}
	}
	if err := r.data.db.WithContext(ctx).Model(&DevicePO{}).Where("id = ?", deviceID).Updates(updates).Error; err != nil {
		return nil, err
	}
	var po DevicePO
	if err := r.data.db.WithContext(ctx).First(&po, deviceID).Error; err != nil {
		return nil, err
	}
	return deviceToBiz(&po), nil
}

func (r *rackRepo) UnmountDevice(ctx context.Context, rackID, deviceID uint) error {
	return r.data.db.WithContext(ctx).Model(&DevicePO{}).
		Where("id = ? AND rack_id = ?", deviceID, rackID).
		Updates(map[string]any{
			"rack_id":       0,
			"rack_u_start":  0,
			"rack_u_height": 0,
			"rack_side":     "",
		}).Error
}

func (r *rackRepo) ListMountedEndpoints(ctx context.Context, rackID uint) ([]*biz.Endpoint, error) {
	var pos []EndpointPO
	if err := r.data.db.WithContext(ctx).
		Where("rack_id = ?", rackID).
		Order("rack_u_start asc, id asc").
		Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.Endpoint, 0, len(pos))
	for i := range pos {
		out = append(out, endpointToBiz(&pos[i]))
	}
	return out, nil
}

func (r *rackRepo) MountEndpoint(ctx context.Context, rackID, endpointID uint, uStart, uHeight int, side string) (*biz.Endpoint, error) {
	if err := r.data.db.WithContext(ctx).Model(&EndpointPO{}).Where("id = ?", endpointID).Updates(map[string]any{
		"rackable":      true,
		"rack_id":       rackID,
		"rack_u_start":  uStart,
		"rack_u_height": uHeight,
		"rack_side":     side,
	}).Error; err != nil {
		return nil, err
	}
	var po EndpointPO
	if err := r.data.db.WithContext(ctx).First(&po, endpointID).Error; err != nil {
		return nil, err
	}
	return endpointToBiz(&po), nil
}

func (r *rackRepo) UnmountEndpoint(ctx context.Context, rackID, endpointID uint) error {
	return r.data.db.WithContext(ctx).Model(&EndpointPO{}).
		Where("id = ? AND rack_id = ?", endpointID, rackID).
		Updates(map[string]any{
			"rack_id":       0,
			"rack_u_start":  0,
			"rack_u_height": 0,
			"rack_side":     "",
		}).Error
}

func (r *rackRepo) GetScene(ctx context.Context, siteID, rackID uint) (*biz.RackScene, error) {
	var racks []*biz.Rack
	if rackID > 0 {
		rk, err := r.Get(ctx, rackID)
		if err != nil {
			return nil, err
		}
		racks = []*biz.Rack{rk}
	} else {
		var err error
		racks, err = r.List(ctx, biz.RackFilter{SiteID: siteID})
		if err != nil {
			return nil, err
		}
	}

	scene := &biz.RackScene{
		Racks:      racks,
		Devices:    make([]*biz.Device, 0),
		Links:      make([]*biz.RackLink, 0),
		Interfaces: make([]*biz.Interface, 0),
		Endpoints:  make([]*biz.Endpoint, 0),
	}
	if len(racks) == 0 {
		return scene, nil
	}

	rackIDs := make([]uint, 0, len(racks))
	for _, rk := range racks {
		rackIDs = append(rackIDs, rk.ID)
	}

	var devPOs []DevicePO
	if err := r.data.db.WithContext(ctx).
		Where("rack_id IN ?", rackIDs).
		Order("rack_id asc, rack_u_start asc, id asc").
		Find(&devPOs).Error; err != nil {
		return nil, err
	}

	var epPOs []EndpointPO
	if err := r.data.db.WithContext(ctx).
		Where("rack_id IN ?", rackIDs).
		Order("rack_id asc, rack_u_start asc, id asc").
		Find(&epPOs).Error; err != nil {
		return nil, err
	}

	devIDs := make([]uint, 0, len(devPOs))
	devByID := make(map[uint]*biz.Device, len(devPOs))
	for i := range devPOs {
		d := deviceToBiz(&devPOs[i])
		scene.Devices = append(scene.Devices, d)
		devIDs = append(devIDs, d.ID)
		devByID[d.ID] = d
	}

	for i := range epPOs {
		e := endpointToBiz(&epPOs[i])
		if d, ok := devByID[e.DeviceID]; ok {
			e.DeviceName = d.Name
		}
		scene.Endpoints = append(scene.Endpoints, e)
	}

	if len(devIDs) > 0 {
		// 填充接口列表、接口数与终端数
		var ifPOs []InterfacePO
		_ = r.data.db.WithContext(ctx).
			Where("device_id IN ?", devIDs).
			Order("device_id asc, if_index asc").
			Find(&ifPOs).Error
		for i := range ifPOs {
			it := interfaceToBiz(&ifPOs[i])
			scene.Interfaces = append(scene.Interfaces, it)
			if d, ok := devByID[it.DeviceID]; ok {
				d.InterfaceCount++
			}
		}
		type cntRow struct {
			DeviceID uint
			Cnt      int
		}
		var epRows []cntRow
		_ = r.data.db.WithContext(ctx).Model(&EndpointPO{}).
			Select("device_id, count(*) as cnt").Where("device_id IN ?", devIDs).Group("device_id").Scan(&epRows).Error
		for _, x := range epRows {
			if d, ok := devByID[x.DeviceID]; ok {
				d.EndpointCount = x.Cnt
			}
		}
	}

	// 查询所有至少一端位于当前场景网络设备中的拓扑链路
	var linkPOs []LinkPO
	if len(devIDs) > 0 {
		if err := r.data.db.WithContext(ctx).
			Where("a_device_id IN ? OR b_device_id IN ?", devIDs, devIDs).
			Order("id asc").
			Find(&linkPOs).Error; err != nil {
			return nil, err
		}
	}

	// 收集对端不在当前场景中的设备名/机柜信息（含已上架终端所接入的交换机）
	missingIDs := make([]uint, 0)
	missingSet := map[uint]bool{}
	addMissing := func(id uint) {
		if id == 0 {
			return
		}
		if _, ok := devByID[id]; !ok && !missingSet[id] {
			missingSet[id] = true
			missingIDs = append(missingIDs, id)
		}
	}
	for _, lp := range linkPOs {
		addMissing(lp.ADeviceID)
		addMissing(lp.BDeviceID)
	}
	for _, ep := range scene.Endpoints {
		addMissing(ep.DeviceID)
	}
	peerMeta := map[uint]DevicePO{}
	if len(missingIDs) > 0 {
		var peers []DevicePO
		_ = r.data.db.WithContext(ctx).Select("id, name, rack_id").Where("id IN ?", missingIDs).Find(&peers).Error
		for _, p := range peers {
			peerMeta[p.ID] = p
		}
	}

	resolveDev := func(id uint) (string, uint) {
		if d, ok := devByID[id]; ok {
			return d.Name, d.RackID
		}
		if p, ok := peerMeta[id]; ok {
			return p.Name, p.RackID
		}
		return "", 0
	}

	for _, lp := range linkPOs {
		aName, aRack := resolveDev(lp.ADeviceID)
		bName, bRack := resolveDev(lp.BDeviceID)
		scene.Links = append(scene.Links, &biz.RackLink{
			ID:          lp.ID,
			Key:         lp.Key,
			ADeviceID:   lp.ADeviceID,
			ADeviceName: aName,
			ARackID:     aRack,
			AIfName:     lp.AIfName,
			BDeviceID:   lp.BDeviceID,
			BDeviceName: bName,
			BRackID:     bRack,
			BIfName:     lp.BIfName,
			Kind:        lp.Kind,
			Status:      lp.Status,
			Members:     []string(lp.Members),
		})
	}

	// 为已上架终端（服务器等）合成其与接入交换机端口的物理连接
	for _, ep := range scene.Endpoints {
		if ep.DeviceID == 0 {
			continue
		}
		swName, swRack := resolveDev(ep.DeviceID)
		if ep.DeviceName == "" {
			ep.DeviceName = swName
		}
		epName := ep.Name
		if epName == "" {
			epName = ep.IP
		}
		if epName == "" {
			epName = ep.MAC
		}
		st := biz.LinkUp
		if ep.Status != biz.EndpointOnline {
			st = biz.LinkDown
		}
		scene.Links = append(scene.Links, &biz.RackLink{
			ID:          1_000_000 + ep.ID,
			Key:         "ep-" + ep.MAC,
			ADeviceID:   ep.DeviceID,
			ADeviceName: swName,
			ARackID:     swRack,
			AIfName:     ep.IfName,
			BDeviceID:   ep.ID,
			BDeviceName: epName,
			BRackID:     ep.RackID,
			BIfName:     "NIC0",
			Kind:        "access",
			Status:      st,
			BIsEndpoint: true,
		})
	}
	return scene, nil
}
