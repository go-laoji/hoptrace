package data

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"hoptrace/internal/biz"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type deviceRepo struct {
	data *Data
}

func NewDeviceRepo(d *Data) biz.DeviceRepo {
	return &deviceRepo{data: d}
}

func (r *deviceRepo) List(ctx context.Context, f biz.DeviceFilter, page, size int) ([]*biz.Device, int64, error) {
	q := r.data.db.WithContext(ctx).Model(&DevicePO{})
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR mgmt_ip LIKE ? OR model LIKE ? OR sys_name LIKE ? OR site LIKE ?", like, like, like, like, like)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Family != "" {
		q = q.Where("family = ?", f.Family)
	}
	if f.Role != "" {
		q = q.Where("role = ?", f.Role)
	}
	if f.Site != "" {
		if f.Site == "__unassigned__" {
			q = q.Where("site = '' OR site IS NULL")
		} else {
			q = q.Where("site = ?", f.Site)
		}
	}
	if f.RackID > 0 {
		q = q.Where("rack_id = ?", f.RackID)
	}
	if f.AgentID > 0 {
		q = q.Where("agent_id = ?", f.AgentID)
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
	var pos []DevicePO
	if err := q.Order("managed desc, id asc").Offset((page - 1) * size).Limit(size).Find(&pos).Error; err != nil {
		return nil, 0, err
	}
	out := make([]*biz.Device, 0, len(pos))
	ids := make([]uint, 0, len(pos))
	for i := range pos {
		out = append(out, deviceToBiz(&pos[i]))
		ids = append(ids, pos[i].ID)
	}
	if len(ids) > 0 {
		ifCnt := r.countByDevice(ctx, &InterfacePO{}, ids)
		epCnt := r.countByDevice(ctx, &EndpointPO{}, ids)
		for _, d := range out {
			d.InterfaceCount = ifCnt[d.ID]
			d.EndpointCount = epCnt[d.ID]
		}
	}
	return out, total, nil
}

func (r *deviceRepo) countByDevice(ctx context.Context, model any, ids []uint) map[uint]int {
	type row struct {
		DeviceID uint
		Cnt      int
	}
	var rows []row
	_ = r.data.db.WithContext(ctx).Model(model).Select("device_id, count(*) as cnt").Where("device_id IN ?", ids).Group("device_id").Scan(&rows).Error
	m := make(map[uint]int, len(rows))
	for _, x := range rows {
		m[x.DeviceID] = x.Cnt
	}
	return m
}

func (r *deviceRepo) ListAll(ctx context.Context) ([]*biz.Device, error) {
	var pos []DevicePO
	if err := r.data.db.WithContext(ctx).Order("id asc").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.Device, 0, len(pos))
	for i := range pos {
		out = append(out, deviceToBiz(&pos[i]))
	}
	return out, nil
}

func (r *deviceRepo) Get(ctx context.Context, id uint) (*biz.Device, error) {
	var po DevicePO
	err := r.data.db.WithContext(ctx).First(&po, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrDeviceNotFound
	}
	if err != nil {
		return nil, err
	}
	d := deviceToBiz(&po)
	var ifc, epc int64
	_ = r.data.db.WithContext(ctx).Model(&InterfacePO{}).Where("device_id = ?", id).Count(&ifc).Error
	_ = r.data.db.WithContext(ctx).Model(&EndpointPO{}).Where("device_id = ?", id).Count(&epc).Error
	d.InterfaceCount, d.EndpointCount = int(ifc), int(epc)
	return d, nil
}

func (r *deviceRepo) FindByIP(ctx context.Context, ip string) (*biz.Device, error) {
	var po DevicePO
	err := r.data.db.WithContext(ctx).Where("mgmt_ip = ?", ip).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return deviceToBiz(&po), nil
}

func (r *deviceRepo) Create(ctx context.Context, d *biz.Device) (*biz.Device, error) {
	po := deviceToPO(d)
	if err := r.data.db.WithContext(ctx).Create(po).Error; err != nil {
		return nil, err
	}
	return deviceToBiz(po), nil
}

func (r *deviceRepo) Update(ctx context.Context, d *biz.Device) error {
	return r.data.db.WithContext(ctx).Save(deviceToPO(d)).Error
}

func (r *deviceRepo) Delete(ctx context.Context, id uint) error {
	return r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, model := range []any{
			&InterfacePO{},
			&InterfaceMetricPO{},
			&DeviceMetricPO{},
			&NeighborPO{},
			&FdbPO{},
			&ArpPO{},
			&WirelessSTAPO{},
			&RouteEntryPO{},
			&VrrpGroupPO{},
			&ConfigBackupPO{},
			&AlertPO{},
		} {
			if err := tx.Where("device_id = ?", id).Delete(model).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("ac_device_id = ?", id).Delete(&WirelessAPPO{}).Error; err != nil {
			return err
		}
		if err := tx.Where("a_device_id = ? OR b_device_id = ?", id, id).Delete(&LinkPO{}).Error; err != nil {
			return err
		}
		_ = tx.Model(&OfficeSeatPO{}).Where("device_id = ?", id).Update("device_id", 0).Error
		_ = tx.Model(&EndpointPO{}).Where("device_id = ?", id).Updates(map[string]any{"device_id": 0, "if_index": 0, "if_name": ""}).Error
		return tx.Delete(&DevicePO{}, id).Error
	})
}

func (r *deviceRepo) ListInterfaces(ctx context.Context, deviceID uint) ([]*biz.Interface, error) {
	var pos []InterfacePO
	if err := r.data.db.WithContext(ctx).Where("device_id = ?", deviceID).Order("if_index asc").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.Interface, 0, len(pos))
	for i := range pos {
		out = append(out, interfaceToBiz(&pos[i]))
	}
	return out, nil
}

func (r *deviceRepo) ListAllInterfaces(ctx context.Context) ([]*biz.Interface, error) {
	var pos []InterfacePO
	if err := r.data.db.WithContext(ctx).Order("device_id asc, if_index asc").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.Interface, 0, len(pos))
	for i := range pos {
		out = append(out, interfaceToBiz(&pos[i]))
	}
	return out, nil
}

func octetDelta(cur, prev uint64) (uint64, bool) {
	if cur >= prev && (cur > 0 || prev > 0) {
		return cur - prev, true
	}
	// 处理 32-bit 计数器(ifInOctets/ifOutOctets)回绕
	if cur < prev && prev <= math.MaxUint32 {
		return (uint64(math.MaxUint32) + 1 - prev) + cur, true
	}
	return 0, false
}

func (r *deviceRepo) SaveSnapshot(ctx context.Context, d *biz.Device, s *biz.Snapshot) error {
	return r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(deviceToPO(d)).Error; err != nil {
			return err
		}
		now := time.Now()
		// 记录设备健康与 Ping 时序采样点(历史清理由后台 TTL Pruner 统一负责)
		_ = tx.Create(&DeviceMetricPO{
			DeviceID:    d.ID,
			At:          now,
			CPUUsage:    d.CPUUsage,
			MemUsage:    d.MemUsage,
			Temperature: d.Temperature,
			PingRttMs:   d.PingRttMs,
			PingLossPct: d.PingLossPct,
			PoeUsedW:    d.PoeUsedW,
		}).Error

		// 读取现存端口以计算流量增量并保持接口 ID 稳定(就地 Upsert 替代全删全插)
		var oldIfs []InterfacePO
		_ = tx.Where("device_id = ?", d.ID).Find(&oldIfs).Error
		oldMap := make(map[int]InterfacePO, len(oldIfs))
		for _, o := range oldIfs {
			oldMap[o.IfIndex] = o
		}

		seenIfIdx := make([]int, 0, len(s.Interfaces))
		if len(s.Interfaces) > 0 {
			rows := make([]InterfacePO, 0, len(s.Interfaces))
			var metrics []InterfaceMetricPO
			for _, it := range s.Interfaces {
				seenIfIdx = append(seenIfIdx, it.IfIndex)
				po := interfaceToPO(d.ID, it)
				po.SampledAt = &now
				if prev, ok := oldMap[it.IfIndex]; ok {
					po.ID = prev.ID
					po.Kind, po.MACCount, po.Neighbor = prev.Kind, prev.MACCount, prev.Neighbor
					if prev.SampledAt != nil && now.After(*prev.SampledAt) {
						secs := now.Sub(*prev.SampledAt).Seconds()
						if secs >= 1 {
							if dIn, ok := octetDelta(po.InOctets, prev.InOctets); ok {
								po.InBps = int64(float64(dIn) * 8 / secs)
							}
							if dOut, ok := octetDelta(po.OutOctets, prev.OutOctets); ok {
								po.OutBps = int64(float64(dOut) * 8 / secs)
							}
							if po.SpeedMbps > 0 {
								peak := po.InBps
								if po.OutBps > peak {
									peak = po.OutBps
								}
								util := float64(peak) * 100 / float64(po.SpeedMbps*1_000_000)
								if util > 100 {
									util = 100
								}
								po.UtilizationPct = math.Round(util*10) / 10
							}
							if po.InBps > 0 || po.OutBps > 0 || po.InErrors > 0 || po.OutErrors > 0 {
								metrics = append(metrics, InterfaceMetricPO{
									DeviceID: d.ID, IfIndex: po.IfIndex, At: now,
									InBps: po.InBps, OutBps: po.OutBps, UtilizationPct: po.UtilizationPct,
									InErrors: po.InErrors, OutErrors: po.OutErrors,
								})
							}
						}
					}
				}
				rows = append(rows, po)
			}
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "device_id"}, {Name: "if_index"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"name", "descr", "alias", "if_type", "speed_mbps", "admin_status", "oper_status",
					"mac", "agg_if_index", "in_octets", "out_octets", "in_bps", "out_bps",
					"utilization_pct", "in_errors", "out_errors", "stp_state", "poe_status",
					"poe_power_w", "optical_present", "optical_rx_dbm", "optical_tx_dbm",
					"optical_temp_c", "optical_bias_ma", "optical_serial", "optical_model",
					"pvid", "port_mode", "sampled_at",
				}),
			}).CreateInBatches(rows, 200).Error; err != nil {
				return err
			}
			if len(oldIfs) > len(seenIfIdx) {
				_ = tx.Where("device_id = ? AND if_index NOT IN ?", d.ID, seenIfIdx).Delete(&InterfacePO{}).Error
			}
			if len(metrics) > 0 {
				_ = tx.CreateInBatches(metrics, 200).Error
			}
		} else if len(oldIfs) > 0 {
			if err := tx.Where("device_id = ?", d.ID).Delete(&InterfacePO{}).Error; err != nil {
				return err
			}
		}

		if err := tx.Where("device_id = ?", d.ID).Delete(&NeighborPO{}).Error; err != nil {
			return err
		}
		if len(s.Neighbors) > 0 {
			rows := make([]NeighborPO, 0, len(s.Neighbors))
			for _, n := range s.Neighbors {
				rows = append(rows, neighborToPO(d.ID, n))
			}
			if err := tx.CreateInBatches(rows, 200).Error; err != nil {
				return err
			}
		}

		if err := tx.Where("device_id = ?", d.ID).Delete(&FdbPO{}).Error; err != nil {
			return err
		}
		if len(s.Fdb) > 0 {
			rows := make([]FdbPO, 0, len(s.Fdb))
			for _, f := range s.Fdb {
				rows = append(rows, FdbPO{DeviceID: d.ID, MAC: f.MAC, VLAN: f.VLAN, IfIndex: f.IfIndex})
			}
			if err := tx.CreateInBatches(rows, 500).Error; err != nil {
				return err
			}
		}

		if err := tx.Where("device_id = ?", d.ID).Delete(&ArpPO{}).Error; err != nil {
			return err
		}
		if len(s.Arp) > 0 {
			rows := make([]ArpPO, 0, len(s.Arp))
			for _, a := range s.Arp {
				rows = append(rows, ArpPO{DeviceID: d.ID, IP: a.IP, MAC: a.MAC, IfIndex: a.IfIndex})
			}
			if err := tx.CreateInBatches(rows, 500).Error; err != nil {
				return err
			}
		}

		if err := tx.Where("device_id = ?", d.ID).Delete(&WirelessSTAPO{}).Error; err != nil {
			return err
		}
		if len(s.Wireless) > 0 {
			rows := make([]WirelessSTAPO, 0, len(s.Wireless))
			for _, w := range s.Wireless {
				rows = append(rows, WirelessSTAPO{
					DeviceID: d.ID, MAC: w.MAC, IP: w.IP, SSID: w.SSID, APName: w.APName, RSSI: w.RSSI, VLAN: w.VLAN,
				})
			}
			if err := tx.CreateInBatches(rows, 200).Error; err != nil {
				return err
			}
		}

		// 三层路由表、VRRP 备份组与无线 AP 台账同步
		_ = tx.Where("device_id = ?", d.ID).Delete(&RouteEntryPO{}).Error
		if len(s.Routes) > 0 {
			rows := make([]RouteEntryPO, 0, len(s.Routes))
			for _, rt := range s.Routes {
				rows = append(rows, RouteEntryPO{
					DeviceID: d.ID, DestCIDR: rt.DestCIDR, NextHop: rt.NextHop,
					IfIndex: rt.IfIndex, IfName: rt.IfName, Protocol: rt.Protocol,
					Metric: rt.Metric, VRF: rt.VRF,
				})
			}
			_ = tx.CreateInBatches(rows, 200).Error
		}

		_ = tx.Where("device_id = ?", d.ID).Delete(&VrrpGroupPO{}).Error
		if len(s.VrrpGroups) > 0 {
			rows := make([]VrrpGroupPO, 0, len(s.VrrpGroups))
			for _, vg := range s.VrrpGroups {
				rows = append(rows, VrrpGroupPO{
					DeviceID: d.ID, VRID: vg.VRID, IfIndex: vg.IfIndex, IfName: vg.IfName,
					State: vg.State, VirtualIP: vg.VirtualIP, Priority: vg.Priority,
				})
			}
			_ = tx.CreateInBatches(rows, 100).Error
		}

		_ = tx.Where("ac_device_id = ?", d.ID).Delete(&WirelessAPPO{}).Error
		if len(s.WirelessAPs) > 0 {
			rows := make([]WirelessAPPO, 0, len(s.WirelessAPs))
			for _, ap := range s.WirelessAPs {
				site := ap.Site
				if site == "" {
					site = d.Site
				}
				rows = append(rows, WirelessAPPO{
					ACDeviceID: d.ID, ACName: d.Name, Name: ap.Name, MAC: ap.MAC, IP: ap.IP,
					Model: ap.Model, Serial: ap.Serial, Status: ap.Status, ClientCount: ap.ClientCount,
					Channel2G: ap.Channel2G, Channel5G: ap.Channel5G, UtilPct: ap.UtilPct,
					GroupName: ap.GroupName, Site: site, UptimeSecs: ap.UptimeSecs, LastSeen: now,
				})
			}
			_ = tx.CreateInBatches(rows, 100).Error
		}
		return nil
	})
}

func (r *deviceRepo) RecordFailure(ctx context.Context, id uint, msg string, offlineAfter int) error {
	var po DevicePO
	if err := r.data.db.WithContext(ctx).First(&po, id).Error; err != nil {
		return err
	}
	now := time.Now()
	po.FailCount++
	po.LastError = msg
	po.LastPollAt = &now
	if offlineAfter <= 0 {
		offlineAfter = 2
	}
	if po.FailCount >= offlineAfter {
		po.Status = biz.StatusOffline
	}
	return r.data.db.WithContext(ctx).Save(&po).Error
}

func (r *deviceRepo) ListNeighbors(ctx context.Context, deviceID uint) ([]*biz.Neighbor, error) {
	var pos []NeighborPO
	if err := r.data.db.WithContext(ctx).Where("device_id = ?", deviceID).Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.Neighbor, 0, len(pos))
	for i := range pos {
		out = append(out, neighborToBiz(&pos[i]))
	}
	return out, nil
}

func (r *deviceRepo) ListAllNeighbors(ctx context.Context) ([]*biz.Neighbor, error) {
	var pos []NeighborPO
	if err := r.data.db.WithContext(ctx).Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.Neighbor, 0, len(pos))
	for i := range pos {
		out = append(out, neighborToBiz(&pos[i]))
	}
	return out, nil
}

func (r *deviceRepo) ListDeviceMetrics(ctx context.Context, deviceID uint, limit int) ([]biz.DeviceMetricPoint, error) {
	if limit <= 0 || limit > 500 {
		limit = 60
	}
	var pos []DeviceMetricPO
	if err := r.data.db.WithContext(ctx).
		Where("device_id = ?", deviceID).
		Order("at desc").Limit(limit).Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]biz.DeviceMetricPoint, 0, len(pos))
	for i := len(pos) - 1; i >= 0; i-- {
		p := pos[i]
		out = append(out, biz.DeviceMetricPoint{
			At: p.At, CPUUsage: p.CPUUsage, MemUsage: p.MemUsage, Temperature: p.Temperature,
			PingRttMs: p.PingRttMs, PingLossPct: p.PingLossPct, PoeUsedW: p.PoeUsedW,
		})
	}
	return out, nil
}

func (r *deviceRepo) ListDeviceRoutes(ctx context.Context, deviceID uint) ([]biz.RouteEntry, []biz.VrrpGroup, error) {
	var rpos []RouteEntryPO
	if err := r.data.db.WithContext(ctx).Where("device_id = ?", deviceID).Order("id asc").Find(&rpos).Error; err != nil {
		return nil, nil, err
	}
	routes := make([]biz.RouteEntry, 0, len(rpos))
	for _, x := range rpos {
		routes = append(routes, biz.RouteEntry{
			DeviceID: x.DeviceID, DestCIDR: x.DestCIDR, NextHop: x.NextHop,
			IfIndex: x.IfIndex, IfName: x.IfName, Protocol: x.Protocol, Metric: x.Metric, VRF: x.VRF,
		})
	}
	var vpos []VrrpGroupPO
	if err := r.data.db.WithContext(ctx).Where("device_id = ?", deviceID).Order("vrid asc").Find(&vpos).Error; err != nil {
		return nil, nil, err
	}
	vrrps := make([]biz.VrrpGroup, 0, len(vpos))
	for _, v := range vpos {
		vrrps = append(vrrps, biz.VrrpGroup{
			DeviceID: v.DeviceID, VRID: v.VRID, IfIndex: v.IfIndex, IfName: v.IfName,
			State: v.State, VirtualIP: v.VirtualIP, Priority: v.Priority,
		})
	}
	return routes, vrrps, nil
}

func (r *deviceRepo) ListWirelessAPs(ctx context.Context, f biz.WirelessAPFilter) ([]*biz.WirelessAP, error) {
	q := r.data.db.WithContext(ctx).Model(&WirelessAPPO{})
	if f.ACDeviceID > 0 {
		q = q.Where("ac_device_id = ?", f.ACDeviceID)
	}
	if s := strings.TrimSpace(f.Site); s != "" {
		q = q.Where("site = ?", s)
	}
	if st := strings.TrimSpace(f.Status); st != "" {
		q = q.Where("status = ?", st)
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR mac LIKE ? OR ip LIKE ? OR model LIKE ? OR ac_name LIKE ?", like, like, like, like, like)
	}
	if len(f.AllowedSites) > 0 {
		q = q.Where("site IN ?", f.AllowedSites)
	}
	var pos []WirelessAPPO
	if err := q.Order("status desc, client_count desc, id asc").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]*biz.WirelessAP, 0, len(pos))
	for i := range pos {
		p := &pos[i]
		out = append(out, &biz.WirelessAP{
			ID: p.ID, ACDeviceID: p.ACDeviceID, ACName: p.ACName, Name: p.Name,
			MAC: p.MAC, IP: p.IP, Model: p.Model, Serial: p.Serial, Status: p.Status,
			ClientCount: p.ClientCount, Channel2G: p.Channel2G, Channel5G: p.Channel5G,
			UtilPct: p.UtilPct, GroupName: p.GroupName, Site: p.Site,
			UptimeSecs: p.UptimeSecs, LastSeen: p.LastSeen,
		})
	}
	return out, nil
}

func (r *deviceRepo) ListInterfaceMetrics(ctx context.Context, deviceID uint, ifIndex, limit int) ([]biz.InterfaceMetricPoint, error) {
	if limit <= 0 || limit > 200 {
		limit = 30
	}
	var pos []InterfaceMetricPO
	if err := r.data.db.WithContext(ctx).
		Where("device_id = ? AND if_index = ?", deviceID, ifIndex).
		Order("at desc").Limit(limit).Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]biz.InterfaceMetricPoint, 0, len(pos))
	for i := len(pos) - 1; i >= 0; i-- {
		p := pos[i]
		out = append(out, biz.InterfaceMetricPoint{
			At: p.At, InBps: p.InBps, OutBps: p.OutBps, UtilizationPct: p.UtilizationPct,
			InErrors: p.InErrors, OutErrors: p.OutErrors,
		})
	}
	return out, nil
}

func (r *deviceRepo) SaveLayout(ctx context.Context, positions []biz.NodePos) error {
	return r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, p := range positions {
			if err := tx.Model(&DevicePO{}).Where("id = ?", p.DeviceID).Updates(map[string]any{
				"pos_x": p.X, "pos_y": p.Y, "has_pos": true,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *deviceRepo) ResetLayout(ctx context.Context) error {
	return r.data.db.WithContext(ctx).Model(&DevicePO{}).Where("has_pos = ?", true).Updates(map[string]any{
		"pos_x": 0, "pos_y": 0, "has_pos": false,
	}).Error
}
