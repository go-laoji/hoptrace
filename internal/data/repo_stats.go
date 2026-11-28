package data

import (
	"context"
	"fmt"
	"strings"
	"time"

	"hoptrace/internal/biz"
)

type statsRepo struct {
	data *Data
}

func NewStatsRepo(d *Data) biz.StatsRepo {
	return &statsRepo{data: d}
}

func (r *statsRepo) Stats(ctx context.Context, now time.Time) (*biz.Stats, error) {
	db := r.data.db.WithContext(ctx)
	s := &biz.Stats{}

	db.Model(&DevicePO{}).Count(&s.DevicesTotal)
	db.Model(&DevicePO{}).Where("managed = ? AND status = ?", true, biz.StatusOnline).Count(&s.DevicesOnline)
	db.Model(&DevicePO{}).Where("managed = ? AND status = ?", true, biz.StatusOffline).Count(&s.DevicesOffline)
	db.Model(&DevicePO{}).Where("managed = ?", false).Count(&s.DevicesUnmanaged)

	db.Model(&LinkPO{}).Count(&s.LinksTotal)
	db.Model(&LinkPO{}).Where("status = ?", biz.LinkDown).Count(&s.LinksDown)
	db.Model(&LinkPO{}).Where("status = ?", biz.LinkStale).Count(&s.LinksStale)

	db.Model(&EndpointPO{}).Count(&s.EndpointsTotal)
	db.Model(&EndpointPO{}).Where("status = ?", biz.EndpointOnline).Count(&s.EndpointsOnline)
	db.Model(&EndpointPO{}).Where("first_seen >= ?", now.Add(-24*time.Hour)).Count(&s.EndpointsNew24h)
	db.Model(&EndpointPO{}).Where("trust = ?", biz.TrustUnknown).Count(&s.EndpointsUntrust)

	type kvRow struct {
		Name  string
		Value int64
	}
	var roles []kvRow
	db.Model(&DevicePO{}).Select("role as name, count(*) as value").Group("role").Scan(&roles)
	for _, x := range roles {
		s.DevicesByRole = append(s.DevicesByRole, biz.KV{Name: x.Name, Value: x.Value})
	}

	var types []kvRow
	db.Model(&EndpointPO{}).Select("type as name, count(*) as value").Group("type").Scan(&types)
	for _, x := range types {
		s.EndpointsByType = append(s.EndpointsByType, biz.KV{Name: x.Name, Value: x.Value})
	}

	var evs []EndpointEventPO
	db.Order("at desc, id desc").Limit(15).Find(&evs)
	for i := range evs {
		s.RecentEvents = append(s.RecentEvents, eventToBiz(&evs[i]))
	}

	s.HotInterfaces = r.loadHotInterfaces(ctx, 15)
	return s, nil
}

func (r *statsRepo) loadHotInterfaces(ctx context.Context, limit int) []*biz.HotInterface {
	db := r.data.db.WithContext(ctx)
	var ifPOs []InterfacePO
	if err := db.
		Where("oper_status = ? AND (in_bps > 0 OR out_bps > 0 OR utilization_pct > 0)", "up").
		Order("utilization_pct desc, (in_bps + out_bps) desc").
		Limit(limit).
		Find(&ifPOs).Error; err != nil || len(ifPOs) == 0 {
		return nil
	}

	// 设备名称与管理 IP 映射
	var devRows []struct {
		ID     uint
		Name   string
		MgmtIP string
	}
	_ = db.Model(&DevicePO{}).Select("id, name, mgmt_ip").Scan(&devRows).Error
	devName := make(map[uint]string, len(devRows))
	devIP := make(map[uint]string, len(devRows))
	for _, d := range devRows {
		if d.Name != "" {
			devName[d.ID] = d.Name
		} else {
			devName[d.ID] = d.MgmtIP
		}
		devIP[d.ID] = d.MgmtIP
	}

	// 拓扑链路索引: (deviceID, ifIndex) -> 对端设备与端口
	type peerInfo struct {
		kind string
		id   uint
		name string
		port string
	}
	linkPeer := make(map[biz.IfKey]peerInfo)
	var links []LinkPO
	_ = db.Find(&links).Error
	for _, l := range links {
		linkPeer[biz.IfKey{DeviceID: l.ADeviceID, IfIndex: l.AIfIndex}] = peerInfo{
			kind: "device", id: l.BDeviceID, name: devName[l.BDeviceID], port: l.BIfName,
		}
		linkPeer[biz.IfKey{DeviceID: l.BDeviceID, IfIndex: l.BIfIndex}] = peerInfo{
			kind: "device", id: l.ADeviceID, name: devName[l.ADeviceID], port: l.AIfName,
		}
	}

	// 接入终端索引: (deviceID, ifIndex) -> 在线终端列表
	devIDSet := map[uint]bool{}
	devIDs := make([]uint, 0)
	for _, it := range ifPOs {
		if !devIDSet[it.DeviceID] {
			devIDSet[it.DeviceID] = true
			devIDs = append(devIDs, it.DeviceID)
		}
	}
	epByIf := make(map[biz.IfKey][]EndpointPO)
	if len(devIDs) > 0 {
		var eps []EndpointPO
		_ = db.Where("device_id IN ? AND status = ?", devIDs, biz.EndpointOnline).Find(&eps).Error
		for _, ep := range eps {
			k := biz.IfKey{DeviceID: ep.DeviceID, IfIndex: ep.IfIndex}
			epByIf[k] = append(epByIf[k], ep)
		}
	}

	out := make([]*biz.HotInterface, 0, len(ifPOs))
	for _, it := range ifPOs {
		totalBps := it.InBps + it.OutBps
		level := "normal"
		if it.UtilizationPct >= 80 || totalBps >= 500_000_000 {
			level = "critical"
		} else if it.UtilizationPct >= 50 || totalBps >= 100_000_000 {
			level = "warning"
		}

		item := &biz.HotInterface{
			DeviceID:       it.DeviceID,
			DeviceName:     devName[it.DeviceID],
			DeviceIP:       devIP[it.DeviceID],
			IfIndex:        it.IfIndex,
			IfName:         it.Name,
			Kind:           it.Kind,
			SpeedMbps:      it.SpeedMbps,
			InBps:          it.InBps,
			OutBps:         it.OutBps,
			TotalBps:       totalBps,
			UtilizationPct: it.UtilizationPct,
			InErrors:       it.InErrors,
			OutErrors:      it.OutErrors,
			Level:          level,
		}

		key := biz.IfKey{DeviceID: it.DeviceID, IfIndex: it.IfIndex}
		if p, ok := linkPeer[key]; ok {
			item.PeerKind = p.kind
			item.PeerID = p.id
			item.PeerName = p.name
			item.PeerPort = p.port
		} else if eps := epByIf[key]; len(eps) > 0 {
			first := eps[0]
			name := strings.TrimSpace(first.Name)
			if name == "" {
				name = first.IP
			}
			if name == "" {
				name = first.MAC
			}
			item.PeerKind = "endpoint"
			item.PeerID = first.ID
			if len(eps) == 1 {
				item.PeerName = name
				if first.IP != "" && first.IP != name {
					item.PeerPort = first.IP
				}
			} else {
				item.PeerName = fmt.Sprintf("%s 等 %d 台终端", name, len(eps))
				item.PeerPort = first.IP
			}
		} else if nb := strings.TrimSpace(it.Neighbor); nb != "" {
			item.PeerKind = "neighbor"
			item.PeerName = nb
		}

		out = append(out, item)
	}
	return out
}
