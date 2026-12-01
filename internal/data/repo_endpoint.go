package data

import (
	"context"
	"errors"
	"strings"
	"time"

	"hoptrace/internal/biz"

	"gorm.io/gorm"
)

type endpointRepo struct {
	data *Data
}

func NewEndpointRepo(d *Data) biz.EndpointRepo {
	return &endpointRepo{data: d}
}

func (r *endpointRepo) deviceNamesByIDs(ctx context.Context, ids []uint) map[uint]string {
	m := make(map[uint]string, len(ids))
	if len(ids) == 0 {
		return m
	}
	seen := make(map[uint]struct{}, len(ids))
	uniq := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			uniq = append(uniq, id)
		}
	}
	if len(uniq) == 0 {
		return m
	}
	var rows []struct {
		ID     uint
		Name   string
		MgmtIP string
	}
	_ = r.data.db.WithContext(ctx).Model(&DevicePO{}).Select("id, name, mgmt_ip").Where("id IN ?", uniq).Scan(&rows).Error
	for _, x := range rows {
		if x.Name != "" {
			m[x.ID] = x.Name
		} else {
			m[x.ID] = x.MgmtIP
		}
	}
	return m
}

func (r *endpointRepo) List(ctx context.Context, f biz.EndpointFilter, page, size int) ([]*biz.Endpoint, int64, error) {
	q := r.data.db.WithContext(ctx).Model(&EndpointPO{})
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("mac LIKE ? OR ip LIKE ? OR name LIKE ? OR vendor LIKE ? OR owner LIKE ? OR tags LIKE ?",
			like, like, like, like, like, like)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Trust != "" {
		q = q.Where("trust = ?", f.Trust)
	}
	if f.Type != "" {
		q = q.Where("type = ?", f.Type)
	}
	if f.DeviceID != 0 {
		q = q.Where("device_id = ?", f.DeviceID)
	}
	if f.AccessType == "wireless" {
		q = q.Where("access_type = ?", "wireless")
	} else if f.AccessType == "wired" {
		q = q.Where("access_type = ? OR access_type = ''", "wired")
	}
	if f.Rackable == "true" {
		q = q.Where("rackable = ? OR type = ?", true, biz.TypeServer)
	} else if f.Rackable == "false" {
		q = q.Where("rackable = ? AND type <> ?", false, biz.TypeServer)
	}
	if f.Site != "" {
		if f.Site == "__unassigned__" {
			q = q.Where("site = '' OR site IS NULL")
		} else {
			q = q.Where("site = ?", f.Site)
		}
	}
	if len(f.AllowedSites) > 0 {
		q = q.Where("site IN ?", f.AllowedSites)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 500 {
		size = 50
	}
	var pos []EndpointPO
	if err := q.Order("status desc, last_seen desc").Offset((page - 1) * size).Limit(size).Find(&pos).Error; err != nil {
		return nil, 0, err
	}
	devIDs := make([]uint, 0, len(pos))
	for i := range pos {
		devIDs = append(devIDs, pos[i].DeviceID)
	}
	names := r.deviceNamesByIDs(ctx, devIDs)
	speeds := r.interfaceSpeedsByDeviceIDs(ctx, devIDs)
	out := make([]*biz.Endpoint, 0, len(pos))
	for i := range pos {
		e := endpointToBiz(&pos[i])
		e.DeviceName = names[e.DeviceID]
		if e.DeviceID > 0 && e.IfIndex > 0 {
			e.PortSpeedMbps = speeds[biz.IfKey{DeviceID: e.DeviceID, IfIndex: e.IfIndex}]
		}
		out = append(out, e)
	}
	return out, total, nil
}

func (r *endpointRepo) ListAll(ctx context.Context) ([]*biz.Endpoint, error) {
	var pos []EndpointPO
	if err := r.data.db.WithContext(ctx).Order("id asc").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.Endpoint, 0, len(pos))
	for i := range pos {
		out = append(out, endpointToBiz(&pos[i]))
	}
	return out, nil
}

func (r *endpointRepo) ListByDevices(ctx context.Context, deviceIDs []uint, onlineOnly bool) ([]*biz.Endpoint, error) {
	if len(deviceIDs) == 0 {
		return nil, nil
	}
	q := r.data.db.WithContext(ctx).Where("device_id IN ?", deviceIDs)
	if onlineOnly {
		q = q.Where("status = ?", biz.EndpointOnline)
	}
	var pos []EndpointPO
	if err := q.Order("if_index asc, id asc").Find(&pos).Error; err != nil {
		return nil, err
	}
	names := r.deviceNamesByIDs(ctx, deviceIDs)
	speeds := r.interfaceSpeedsByDeviceIDs(ctx, deviceIDs)
	out := make([]*biz.Endpoint, 0, len(pos))
	for i := range pos {
		e := endpointToBiz(&pos[i])
		e.DeviceName = names[e.DeviceID]
		if e.DeviceID > 0 && e.IfIndex > 0 {
			e.PortSpeedMbps = speeds[biz.IfKey{DeviceID: e.DeviceID, IfIndex: e.IfIndex}]
		}
		out = append(out, e)
	}
	return out, nil
}

func (r *endpointRepo) Get(ctx context.Context, id uint) (*biz.Endpoint, error) {
	var po EndpointPO
	err := r.data.db.WithContext(ctx).First(&po, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrEndpointNotFound
	}
	if err != nil {
		return nil, err
	}
	e := endpointToBiz(&po)
	e.DeviceName = r.deviceNamesByIDs(ctx, []uint{e.DeviceID})[e.DeviceID]
	if e.DeviceID > 0 && e.IfIndex > 0 {
		e.PortSpeedMbps = r.interfaceSpeedsByDeviceIDs(ctx, []uint{e.DeviceID})[biz.IfKey{DeviceID: e.DeviceID, IfIndex: e.IfIndex}]
	}
	return e, nil
}

func (r *endpointRepo) interfaceSpeedsByDeviceIDs(ctx context.Context, deviceIDs []uint) map[biz.IfKey]int64 {
	uniq := make([]uint, 0, len(deviceIDs))
	seen := make(map[uint]bool, len(deviceIDs))
	for _, id := range deviceIDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	out := make(map[biz.IfKey]int64)
	if len(uniq) == 0 {
		return out
	}
	type row struct {
		DeviceID  uint
		IfIndex   int
		SpeedMbps int64
	}
	var rows []row
	if err := r.data.db.WithContext(ctx).Model(&InterfacePO{}).
		Select("device_id, if_index, speed_mbps").
		Where("device_id IN ?", uniq).
		Scan(&rows).Error; err != nil {
		return out
	}
	for _, x := range rows {
		if x.SpeedMbps > 0 {
			out[biz.IfKey{DeviceID: x.DeviceID, IfIndex: x.IfIndex}] = x.SpeedMbps
		}
	}
	return out
}

func (r *endpointRepo) FindByMAC(ctx context.Context, mac string) (*biz.Endpoint, error) {
	var po EndpointPO
	err := r.data.db.WithContext(ctx).Where("mac = ?", mac).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	e := endpointToBiz(&po)
	e.DeviceName = r.deviceNamesByIDs(ctx, []uint{e.DeviceID})[e.DeviceID]
	return e, nil
}

func (r *endpointRepo) ListWireless(ctx context.Context) ([]biz.WirelessSTA, error) {
	var pos []WirelessSTAPO
	if err := r.data.db.WithContext(ctx).Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]biz.WirelessSTA, 0, len(pos))
	for _, p := range pos {
		out = append(out, biz.WirelessSTA{
			DeviceID: p.DeviceID, MAC: p.MAC, IP: p.IP, SSID: p.SSID, APName: p.APName, RSSI: p.RSSI, VLAN: p.VLAN,
		})
	}
	return out, nil
}

func (r *endpointRepo) Update(ctx context.Context, e *biz.Endpoint) error {
	return r.data.db.WithContext(ctx).Save(endpointToPO(e)).Error
}

func (r *endpointRepo) Delete(ctx context.Context, id uint) error {
	return r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("endpoint_id = ?", id).Delete(&EndpointLocationPO{}).Error; err != nil {
			return err
		}
		if err := tx.Where("endpoint_id = ?", id).Delete(&EndpointEventPO{}).Error; err != nil {
			return err
		}
		return tx.Delete(&EndpointPO{}, id).Error
	})
}

func (r *endpointRepo) CountByDevice(ctx context.Context) (map[uint]int, error) {
	type row struct {
		DeviceID uint
		Cnt      int
	}
	var rows []row
	err := r.data.db.WithContext(ctx).Model(&EndpointPO{}).
		Select("device_id, count(*) as cnt").Group("device_id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	m := make(map[uint]int, len(rows))
	for _, x := range rows {
		m[x.DeviceID] = x.Cnt
	}
	return m, nil
}

func (r *endpointRepo) ListFdb(ctx context.Context) ([]biz.FdbEntry, error) {
	var pos []FdbPO
	if err := r.data.db.WithContext(ctx).Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]biz.FdbEntry, 0, len(pos))
	for _, p := range pos {
		out = append(out, biz.FdbEntry{DeviceID: p.DeviceID, MAC: p.MAC, VLAN: p.VLAN, IfIndex: p.IfIndex})
	}
	return out, nil
}

func (r *endpointRepo) ListArp(ctx context.Context) ([]biz.ArpEntry, error) {
	var pos []ArpPO
	if err := r.data.db.WithContext(ctx).Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]biz.ArpEntry, 0, len(pos))
	for _, p := range pos {
		out = append(out, biz.ArpEntry{DeviceID: p.DeviceID, IP: p.IP, MAC: p.MAC, IfIndex: p.IfIndex})
	}
	return out, nil
}

func (r *endpointRepo) ApplyChanges(ctx context.Context, changes []*biz.EndpointChange, now time.Time) error {
	return r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		heartbeatIDs := make([]uint, 0, len(changes))
		var eventBatch []*EndpointEventPO
		var locBatch []*EndpointLocationPO

		for _, ch := range changes {
			if !ch.IsNew && ch.HeartbeatOnly && ch.Endpoint.ID > 0 {
				heartbeatIDs = append(heartbeatIDs, ch.Endpoint.ID)
				continue
			}
			po := endpointToPO(ch.Endpoint)
			if ch.IsNew {
				if err := tx.Create(po).Error; err != nil {
					return err
				}
				ch.Endpoint.ID = po.ID
			} else {
				if err := tx.Save(po).Error; err != nil {
					return err
				}
			}
			if ch.LocationChanged {
				if !ch.IsNew {
					if err := tx.Model(&EndpointLocationPO{}).
						Where("endpoint_id = ? AND until IS NULL", po.ID).
						Update("until", now).Error; err != nil {
						return err
					}
				}
				locBatch = append(locBatch, &EndpointLocationPO{
					EndpointID: po.ID, DeviceID: po.DeviceID, IfIndex: po.IfIndex,
					IfName: po.IfName, VLAN: po.VLAN, Since: now,
				})
			}
			for _, ev := range ch.Events {
				eventBatch = append(eventBatch, &EndpointEventPO{
					EndpointID: po.ID, MAC: ev.MAC, IP: ev.IP, Name: ev.Name,
					Type: ev.Type, Detail: ev.Detail, At: ev.At,
				})
			}
		}

		for start := 0; start < len(heartbeatIDs); start += 500 {
			end := start + 500
			if end > len(heartbeatIDs) {
				end = len(heartbeatIDs)
			}
			if err := tx.Model(&EndpointPO{}).
				Where("id IN ?", heartbeatIDs[start:end]).
				Updates(map[string]any{"last_seen": now, "miss_count": 0}).Error; err != nil {
				return err
			}
		}
		if len(locBatch) > 0 {
			if err := tx.CreateInBatches(locBatch, 200).Error; err != nil {
				return err
			}
		}
		if len(eventBatch) > 0 {
			if err := tx.CreateInBatches(eventBatch, 200).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *endpointRepo) Locations(ctx context.Context, endpointID uint) ([]*biz.EndpointLocation, error) {
	var pos []EndpointLocationPO
	if err := r.data.db.WithContext(ctx).Where("endpoint_id = ?", endpointID).Order("since desc").Limit(50).Find(&pos).Error; err != nil {
		return nil, err
	}
	devIDs := make([]uint, 0, len(pos))
	for _, p := range pos {
		devIDs = append(devIDs, p.DeviceID)
	}
	names := r.deviceNamesByIDs(ctx, devIDs)
	out := make([]*biz.EndpointLocation, 0, len(pos))
	for _, p := range pos {
		out = append(out, &biz.EndpointLocation{
			ID: p.ID, EndpointID: p.EndpointID, DeviceID: p.DeviceID, DeviceName: names[p.DeviceID],
			IfIndex: p.IfIndex, IfName: p.IfName, VLAN: p.VLAN, Since: p.Since, Until: p.Until,
		})
	}
	return out, nil
}

func (r *endpointRepo) Events(ctx context.Context, f biz.EventFilter, page, size int) ([]*biz.EndpointEvent, int64, error) {
	q := r.data.db.WithContext(ctx).Model(&EndpointEventPO{})
	if f.EndpointID != 0 {
		q = q.Where("endpoint_id = ?", f.EndpointID)
	}
	if f.Type != "" {
		q = q.Where("type = ?", f.Type)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 200 {
		size = 50
	}
	var pos []EndpointEventPO
	if err := q.Order("at desc, id desc").Offset((page - 1) * size).Limit(size).Find(&pos).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*biz.EndpointEvent, 0, len(pos))
	for i := range pos {
		out = append(out, eventToBiz(&pos[i]))
	}
	return out, total, nil
}
