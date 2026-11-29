package data

import (
	"context"
	"errors"
	"time"

	"hoptrace/internal/biz"

	"gorm.io/gorm"
)

// OfficeZonePO 办公区划区/小房间持久化对象。
type OfficeZonePO struct {
	ID          uint    `gorm:"primaryKey"`
	SiteID      uint    `gorm:"index"`
	Name        string  `gorm:"size:120"`
	Code        string  `gorm:"size:40"`
	Kind        string  `gorm:"size:24;index"`
	Rows        int
	Cols        int
	PosX        float64
	PosZ        float64
	RotationDeg float64
	WidthM      float64
	DepthM      float64
	Color       string `gorm:"size:32"`
	Description string `gorm:"size:500"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (OfficeZonePO) TableName() string { return "office_zones" }

// OfficeSeatPO 办公区工位绑定持久化对象。
type OfficeSeatPO struct {
	ID         uint   `gorm:"primaryKey"`
	SiteID     uint   `gorm:"index"`
	ZoneID     uint   `gorm:"uniqueIndex:idx_office_seat_pos"`
	Row        int    `gorm:"uniqueIndex:idx_office_seat_pos"`
	Col        int    `gorm:"uniqueIndex:idx_office_seat_pos"`
	Label      string `gorm:"size:64"`
	EndpointID uint   `gorm:"index"`
	DeviceID   uint   `gorm:"index"`
	Remark     string `gorm:"size:300"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (OfficeSeatPO) TableName() string { return "office_seats" }

func officeZoneToPO(z *biz.OfficeZone) *OfficeZonePO {
	return &OfficeZonePO{
		ID:          z.ID,
		SiteID:      z.SiteID,
		Name:        z.Name,
		Code:        z.Code,
		Kind:        z.Kind,
		Rows:        z.Rows,
		Cols:        z.Cols,
		PosX:        z.PosX,
		PosZ:        z.PosZ,
		RotationDeg: z.RotationDeg,
		WidthM:      z.WidthM,
		DepthM:      z.DepthM,
		Color:       z.Color,
		Description: z.Description,
		CreatedAt:   z.CreatedAt,
	}
}

func officeZoneToBiz(p *OfficeZonePO) *biz.OfficeZone {
	return &biz.OfficeZone{
		ID:          p.ID,
		SiteID:      p.SiteID,
		Name:        p.Name,
		Code:        p.Code,
		Kind:        p.Kind,
		Rows:        p.Rows,
		Cols:        p.Cols,
		PosX:        p.PosX,
		PosZ:        p.PosZ,
		RotationDeg: p.RotationDeg,
		WidthM:      p.WidthM,
		DepthM:      p.DepthM,
		Color:       p.Color,
		Description: p.Description,
		SeatCount:   p.Rows * p.Cols,
		CreatedAt:   p.CreatedAt,
	}
}

func officeSeatToBiz(p *OfficeSeatPO) *biz.OfficeSeat {
	return &biz.OfficeSeat{
		ID:         p.ID,
		SiteID:     p.SiteID,
		ZoneID:     p.ZoneID,
		Row:        p.Row,
		Col:        p.Col,
		Label:      p.Label,
		EndpointID: p.EndpointID,
		DeviceID:   p.DeviceID,
		Remark:     p.Remark,
	}
}

type officeRepo struct {
	data *Data
}

func NewOfficeRepo(d *Data) biz.OfficeRepo {
	return &officeRepo{data: d}
}

func (r *officeRepo) fillZoneStats(ctx context.Context, zones []*biz.OfficeZone) {
	if len(zones) == 0 {
		return
	}
	zoneIDs := make([]uint, 0, len(zones))
	siteIDSet := map[uint]bool{}
	siteIDs := make([]uint, 0)
	for _, z := range zones {
		zoneIDs = append(zoneIDs, z.ID)
		if z.SiteID > 0 && !siteIDSet[z.SiteID] {
			siteIDSet[z.SiteID] = true
			siteIDs = append(siteIDs, z.SiteID)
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

	type row struct {
		ZoneID uint
		Cnt    int
	}
	var rows []row
	_ = r.data.db.WithContext(ctx).Model(&OfficeSeatPO{}).
		Select("zone_id, count(*) as cnt").
		Where("zone_id IN ? AND (endpoint_id > 0 OR device_id > 0)", zoneIDs).
		Group("zone_id").
		Scan(&rows).Error
	assigned := map[uint]int{}
	for _, x := range rows {
		assigned[x.ZoneID] = x.Cnt
	}

	for _, z := range zones {
		z.SiteName = siteNames[z.SiteID]
		z.SeatCount = z.Rows * z.Cols
		z.AssignedCount = assigned[z.ID]
	}
}

func (r *officeRepo) ListZones(ctx context.Context, siteID uint) ([]*biz.OfficeZone, error) {
	q := r.data.db.WithContext(ctx).Model(&OfficeZonePO{})
	if siteID > 0 {
		q = q.Where("site_id = ?", siteID)
	}
	var pos []OfficeZonePO
	if err := q.Order("id asc").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.OfficeZone, 0, len(pos))
	for i := range pos {
		out = append(out, officeZoneToBiz(&pos[i]))
	}
	r.fillZoneStats(ctx, out)
	return out, nil
}

func (r *officeRepo) GetZone(ctx context.Context, id uint) (*biz.OfficeZone, error) {
	var po OfficeZonePO
	err := r.data.db.WithContext(ctx).First(&po, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrSiteNotFound
	}
	if err != nil {
		return nil, err
	}
	out := officeZoneToBiz(&po)
	r.fillZoneStats(ctx, []*biz.OfficeZone{out})
	return out, nil
}

func (r *officeRepo) CreateZone(ctx context.Context, z *biz.OfficeZone) (*biz.OfficeZone, error) {
	po := officeZoneToPO(z)
	if err := r.data.db.WithContext(ctx).Create(po).Error; err != nil {
		return nil, err
	}
	out := officeZoneToBiz(po)
	r.fillZoneStats(ctx, []*biz.OfficeZone{out})
	return out, nil
}

func (r *officeRepo) UpdateZone(ctx context.Context, z *biz.OfficeZone) (*biz.OfficeZone, error) {
	err := r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&OfficeZonePO{}).Where("id = ?", z.ID).Updates(map[string]any{
			"name":        z.Name,
			"code":        z.Code,
			"kind":        z.Kind,
			"rows":        z.Rows,
			"cols":        z.Cols,
			"pos_x":        z.PosX,
			"pos_z":        z.PosZ,
			"rotation_deg": z.RotationDeg,
			"width_m":      z.WidthM,
			"depth_m":     z.DepthM,
			"color":       z.Color,
			"description": z.Description,
		}).Error; err != nil {
			return err
		}
		// 清理超出新行列范围的旧工位绑定
		return tx.Where("zone_id = ? AND (row > ? OR col > ?)", z.ID, z.Rows, z.Cols).Delete(&OfficeSeatPO{}).Error
	})
	if err != nil {
		return nil, err
	}
	return r.GetZone(ctx, z.ID)
}

func (r *officeRepo) DeleteZone(ctx context.Context, id uint) error {
	return r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("zone_id = ?", id).Delete(&OfficeSeatPO{}).Error; err != nil {
			return err
		}
		res := tx.Delete(&OfficeZonePO{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return biz.ErrSiteNotFound
		}
		return nil
	})
}

func (r *officeRepo) AssignSeat(ctx context.Context, seat *biz.OfficeSeat, siteName string) (*biz.OfficeSeat, error) {
	var saved OfficeSeatPO
	err := r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 同一台终端只允许绑定一个工位，先清理它在其它工位的旧绑定
		if seat.EndpointID > 0 {
			if err := tx.Where("endpoint_id = ? AND NOT (zone_id = ? AND row = ? AND col = ?)",
				seat.EndpointID, seat.ZoneID, seat.Row, seat.Col).Delete(&OfficeSeatPO{}).Error; err != nil {
				return err
			}
			// 若终端尚未归属站点，自动归属到此办公区
			if siteName != "" {
				_ = tx.Model(&EndpointPO{}).Where("id = ? AND (site = '' OR site IS NULL)", seat.EndpointID).Update("site", siteName).Error
			}
		}

		var existing OfficeSeatPO
		findErr := tx.Where("zone_id = ? AND row = ? AND col = ?", seat.ZoneID, seat.Row, seat.Col).First(&existing).Error
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			saved = OfficeSeatPO{
				SiteID:     seat.SiteID,
				ZoneID:     seat.ZoneID,
				Row:        seat.Row,
				Col:        seat.Col,
				Label:      seat.Label,
				EndpointID: seat.EndpointID,
				DeviceID:   seat.DeviceID,
				Remark:     seat.Remark,
			}
			return tx.Create(&saved).Error
		}
		if findErr != nil {
			return findErr
		}
		existing.Label = seat.Label
		existing.EndpointID = seat.EndpointID
		existing.DeviceID = seat.DeviceID
		existing.Remark = seat.Remark
		if err := tx.Save(&existing).Error; err != nil {
			return err
		}
		saved = existing
		return nil
	})
	if err != nil {
		return nil, err
	}
	return officeSeatToBiz(&saved), nil
}

func (r *officeRepo) ClearSeat(ctx context.Context, zoneID uint, row, col int) error {
	return r.data.db.WithContext(ctx).
		Where("zone_id = ? AND row = ? AND col = ?", zoneID, row, col).
		Delete(&OfficeSeatPO{}).Error
}

func (r *officeRepo) GetScene(ctx context.Context, siteID uint) (*biz.OfficeScene, error) {
	zones, err := r.ListZones(ctx, siteID)
	if err != nil {
		return nil, err
	}
	scene := &biz.OfficeScene{
		Zones:     zones,
		Seats:     make([]*biz.OfficeSeat, 0),
		Endpoints: make([]*biz.Endpoint, 0),
		Devices:   make([]*biz.Device, 0),
	}
	if len(zones) == 0 {
		return scene, nil
	}

	zoneIDs := make([]uint, 0, len(zones))
	for _, z := range zones {
		zoneIDs = append(zoneIDs, z.ID)
	}
	var seatPOs []OfficeSeatPO
	if err := r.data.db.WithContext(ctx).
		Where("zone_id IN ?", zoneIDs).
		Order("zone_id asc, row asc, col asc").
		Find(&seatPOs).Error; err != nil {
		return nil, err
	}

	epIDSet := map[uint]bool{}
	epIDs := make([]uint, 0)
	devIDSet := map[uint]bool{}
	devIDs := make([]uint, 0)

	for i := range seatPOs {
		s := officeSeatToBiz(&seatPOs[i])
		scene.Seats = append(scene.Seats, s)
		if s.EndpointID > 0 && !epIDSet[s.EndpointID] {
			epIDSet[s.EndpointID] = true
			epIDs = append(epIDs, s.EndpointID)
		}
		if s.DeviceID > 0 && !devIDSet[s.DeviceID] {
			devIDSet[s.DeviceID] = true
			devIDs = append(devIDs, s.DeviceID)
		}
	}

	if len(epIDs) > 0 {
		var epPOs []EndpointPO
		_ = r.data.db.WithContext(ctx).Where("id IN ?", epIDs).Find(&epPOs).Error
		for i := range epPOs {
			e := endpointToBiz(&epPOs[i])
			scene.Endpoints = append(scene.Endpoints, e)
			if e.DeviceID > 0 && !devIDSet[e.DeviceID] {
				devIDSet[e.DeviceID] = true
				devIDs = append(devIDs, e.DeviceID)
			}
		}
	}

	devNames := map[uint]string{}
	if len(devIDs) > 0 {
		var devPOs []DevicePO
		_ = r.data.db.WithContext(ctx).Where("id IN ?", devIDs).Find(&devPOs).Error
		for i := range devPOs {
			d := deviceToBiz(&devPOs[i])
			scene.Devices = append(scene.Devices, d)
			devNames[d.ID] = d.Name
		}
	}
	for _, e := range scene.Endpoints {
		if e.DeviceName == "" && e.DeviceID > 0 {
			e.DeviceName = devNames[e.DeviceID]
		}
	}
	return scene, nil
}
