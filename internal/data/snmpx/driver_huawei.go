package snmpx

import (
	"context"
	"strconv"
	"strings"

	"hoptrace/internal/biz"
)

const (
	// HUAWEI-L2MAM-MIB (华为带 VLAN 的动态 MAC 表; 当 Q-BRIDGE-MIB 为空时作为优先兜底)
	oidHwDynFdbPort = "1.3.6.1.4.1.2011.5.25.42.2.1.3.1.4"

	// HUAWEI-ENTITY-EXTENT-MIB (企业号 2011)
	oidHwEntityCPUUsage    = "1.3.6.1.4.1.2011.5.25.31.1.1.1.1.5"
	oidHwEntityMemUsage    = "1.3.6.1.4.1.2011.5.25.31.1.1.1.1.7"
	oidHwEntityTemperature = "1.3.6.1.4.1.2011.5.25.31.1.1.1.1.11"

	// HUAWEI-IF-EXT-MIB (华为 Eth-Trunk 聚合口与成员映射, 已在 S9312 VRP 5.130 真机校准)
	oidHwTrunkIfIndex   = "1.3.6.1.4.1.2011.5.25.41.1.3.3.1.4"
	oidHwTrunkMemStatus = "1.3.6.1.4.1.2011.5.25.41.1.4.1.1.2"

	// HUAWEI-WLAN-STATION-MIB (华为无线控制器 AC STA 关联表; 索引为 6 字节 MAC 十进制)
	oidHwWlanStaAPName = "1.3.6.1.4.1.2011.6.139.18.1.2.1.4"
	oidHwWlanStaSSID   = "1.3.6.1.4.1.2011.6.139.18.1.2.1.19"
	oidHwWlanStaVLAN   = "1.3.6.1.4.1.2011.6.139.18.1.2.1.24"
	oidHwWlanStaIP     = "1.3.6.1.4.1.2011.6.139.18.1.2.1.26"
	oidHwWlanStaRSSI   = "1.3.6.1.4.1.2011.6.139.18.1.2.1.40"

	// HUAWEI-WLAN-AP-MIB (华为无线 AC 纳管 AP 列表; 索引为 6 字节 AP MAC 十进制)
	oidHwWlanApName      = "1.3.6.1.4.1.2011.6.139.13.3.3.1.4"
	oidHwWlanApGroup     = "1.3.6.1.4.1.2011.6.139.13.3.3.1.5"
	oidHwWlanApModel     = "1.3.6.1.4.1.2011.6.139.13.3.3.1.3"
	oidHwWlanApSerial    = "1.3.6.1.4.1.2011.6.139.13.3.3.1.2"
	oidHwWlanApRunStatus = "1.3.6.1.4.1.2011.6.139.13.3.3.1.6"  // 8=normal, 4=fault, other=offline
	oidHwWlanApIP        = "1.3.6.1.4.1.2011.6.139.13.3.3.1.13"
	oidHwWlanApOnlineUsers = "1.3.6.1.4.1.2011.6.139.13.3.3.1.44"
	oidHwWlanApUpTime    = "1.3.6.1.4.1.2011.6.139.13.3.3.1.19"

	// HUAWEI-POE-MIB 单端口供电毫瓦(mW)
	oidHwPoePortPowerMw = "1.3.6.1.4.1.2011.5.25.195.3.1.15"

	// HUAWEI-ENTITY-EXTENT-MIB 光模块诊断表(此处使用 ifIndex 关联的百倍 dBm/℃/mA 指标)
	oidHwOptTemp   = "1.3.6.1.4.1.2011.5.25.31.1.1.3.1.5"
	oidHwOptBias   = "1.3.6.1.4.1.2011.5.25.31.1.1.3.1.7"
	oidHwOptRxDbm  = "1.3.6.1.4.1.2011.5.25.31.1.1.3.1.8"  // 单位 0.01 dBm
	oidHwOptTxDbm  = "1.3.6.1.4.1.2011.5.25.31.1.1.3.1.9"  // 单位 0.01 dBm
	oidHwOptSerial = "1.3.6.1.4.1.2011.5.25.31.1.1.3.1.4"
	oidHwOptModel  = "1.3.6.1.4.1.2011.5.25.31.1.1.3.1.12"

	// HUAWEI-HRP-MIB 防火墙双机热备状态 (1=active/master, 2=standby/backup)
	oidHwHrpLocalState = "1.3.6.1.4.1.2011.6.122.51.1.2.0"
)

type huaweiDriver struct{ baseDriver }

func (huaweiDriver) Name() string { return "Huawei" }

func (huaweiDriver) Capabilities() DriverCapabilities {
	return DriverCapabilities{
		WirelessAC: true,
		OpticalDOM: true,
		PoEPower:   true,
		HASync:     true,
	}
}

func (huaweiDriver) Match(sys biz.SysInfo) bool {
	return hasEnterprisePrefix(sys.ObjectID, "2011") || strings.Contains(strings.ToLower(sys.Descr), "huawei")
}

func (huaweiDriver) ReadHealth(ctx context.Context, sess Session) (cpu, mem, temp int) {
	return walkMaxInt(ctx, sess, oidHwEntityCPUUsage, 0, 100),
		walkMaxInt(ctx, sess, oidHwEntityMemUsage, 0, 100),
		walkMaxInt(ctx, sess, oidHwEntityTemperature, 0, 120)
}

func (huaweiDriver) ReadLAGMembers(ctx context.Context, sess Session) map[int]int {
	trunkIf := map[int]int{}
	if pdus, err := sess.Walk(ctx, oidHwTrunkIfIndex); err == nil {
		for _, p := range pdus {
			if tIdx, err := strconv.Atoi(suffix(p.OID, oidHwTrunkIfIndex)); err == nil {
				trunkIf[tIdx] = int(pduInt64(p))
			}
		}
	}
	if len(trunkIf) == 0 {
		return nil
	}
	out := map[int]int{}
	if pdus, err := sess.Walk(ctx, oidHwTrunkMemStatus); err == nil {
		for _, p := range pdus {
			parts := strings.Split(suffix(p.OID, oidHwTrunkMemStatus), ".")
			if len(parts) != 2 {
				continue
			}
			tIdx, err1 := strconv.Atoi(parts[0])
			memIf, err2 := strconv.Atoi(parts[1])
			if err1 != nil || err2 != nil {
				continue
			}
			if agg := trunkIf[tIdx]; agg > 0 && agg != memIf {
				out[memIf] = agg
			}
		}
	}
	return out
}

func (huaweiDriver) ReadPrivateFDB(ctx context.Context, sess Session) []biz.FdbEntry {
	hwPorts, err := sess.Walk(ctx, oidHwDynFdbPort)
	if err != nil || len(hwPorts) == 0 {
		return nil
	}
	var out []biz.FdbEntry
	for _, p := range hwPorts {
		parts := strings.Split(suffix(p.OID, oidHwDynFdbPort), ".")
		if len(parts) < 7 {
			continue
		}
		mac := oidPartsToMAC(parts[0:6])
		vlan, err := strconv.Atoi(parts[6])
		if !biz.ValidEndpointMAC(mac) || err != nil || vlan <= 0 || vlan > 4094 {
			continue
		}
		ifIdx := int(pduInt64(p))
		if ifIdx <= 0 {
			continue
		}
		out = append(out, biz.FdbEntry{MAC: mac, VLAN: vlan, IfIndex: ifIdx})
	}
	return out
}

func (huaweiDriver) ReadWirelessSTAs(ctx context.Context, sess Session) []biz.WirelessSTA {
	byMAC := map[string]*biz.WirelessSTA{}
	get := func(mac string) *biz.WirelessSTA {
		s := byMAC[mac]
		if s == nil {
			s = &biz.WirelessSTA{MAC: mac, VLAN: 1}
			byMAC[mac] = s
		}
		return s
	}
	walkSTA := func(oid string, fn func(s *biz.WirelessSTA, p PDU)) {
		pdus, err := sess.Walk(ctx, oid)
		if err != nil {
			return
		}
		for _, p := range pdus {
			parts := strings.Split(suffix(p.OID, oid), ".")
			if len(parts) < 6 {
				continue
			}
			mac := oidPartsToMAC(parts[len(parts)-6:])
			if !biz.ValidEndpointMAC(mac) {
				continue
			}
			fn(get(mac), p)
		}
	}
	walkSTA(oidHwWlanStaAPName, func(s *biz.WirelessSTA, p PDU) { s.APName = pduString(p) })
	walkSTA(oidHwWlanStaSSID, func(s *biz.WirelessSTA, p PDU) { s.SSID = pduString(p) })
	walkSTA(oidHwWlanStaVLAN, func(s *biz.WirelessSTA, p PDU) { s.VLAN = int(pduInt64(p)) })
	walkSTA(oidHwWlanStaIP, func(s *biz.WirelessSTA, p PDU) { s.IP = pduString(p) })
	walkSTA(oidHwWlanStaRSSI, func(s *biz.WirelessSTA, p PDU) { s.RSSI = int(pduInt64(p)) })

	if len(byMAC) == 0 {
		return nil
	}
	out := make([]biz.WirelessSTA, 0, len(byMAC))
	for _, s := range byMAC {
		out = append(out, *s)
	}
	return out
}

func (huaweiDriver) NormalizeInterface(it *biz.Interface) {
	// 华为 VRP 5 的 Eth-Trunk 上报 ifType=6, 统一规范为 161 (ieee8023adLag)
	if strings.HasPrefix(strings.ToLower(it.Name), "eth-trunk") {
		it.IfType = 161
	}
}

func (huaweiDriver) ReadPortPoEWatts(ctx context.Context, sess Session) map[int]float64 {
	pdus, err := sess.Walk(ctx, oidHwPoePortPowerMw)
	if err != nil || len(pdus) == 0 {
		return nil
	}
	out := make(map[int]float64, len(pdus))
	for _, p := range pdus {
		if idx, err := strconv.Atoi(suffix(p.OID, oidHwPoePortPowerMw)); err == nil && idx > 0 {
			if mw := pduInt64(p); mw > 0 {
				out[idx] = float64(mw) / 1000.0
			}
		}
	}
	return out
}

func (huaweiDriver) ReadOpticalDOM(ctx context.Context, sess Session) map[int]PortOpticalDOM {
	rxPdus, err := sess.Walk(ctx, oidHwOptRxDbm)
	if err != nil || len(rxPdus) == 0 {
		return nil
	}
	out := make(map[int]PortOpticalDOM, len(rxPdus))
	for _, p := range rxPdus {
		idx, err := strconv.Atoi(suffix(p.OID, oidHwOptRxDbm))
		if err != nil || idx <= 0 {
			continue
		}
		v := pduInt64(p)
		if v == 0 || v <= -4000 || v >= 2000 {
			continue
		}
		d := out[idx]
		d.RxDbm = float64(v) / 100.0
		out[idx] = d
	}
	if len(out) == 0 {
		return nil
	}
	walkOpt := func(oid string, fn func(d *PortOpticalDOM, p PDU)) {
		pdus, err := sess.Walk(ctx, oid)
		if err != nil {
			return
		}
		for _, p := range pdus {
			idx, err := strconv.Atoi(suffix(p.OID, oid))
			if err != nil {
				continue
			}
			if cur, ok := out[idx]; ok {
				fn(&cur, p)
				out[idx] = cur
			}
		}
	}
	walkOpt(oidHwOptTxDbm, func(d *PortOpticalDOM, p PDU) { d.TxDbm = float64(pduInt64(p)) / 100.0 })
	walkOpt(oidHwOptTemp, func(d *PortOpticalDOM, p PDU) { d.TempC = float64(pduInt64(p)) })
	walkOpt(oidHwOptBias, func(d *PortOpticalDOM, p PDU) { d.BiasMa = float64(pduInt64(p)) / 100.0 })
	walkOpt(oidHwOptSerial, func(d *PortOpticalDOM, p PDU) { d.Serial = pduString(p) })
	walkOpt(oidHwOptModel, func(d *PortOpticalDOM, p PDU) { d.Model = pduString(p) })
	return out
}

func (huaweiDriver) ReadHAState(ctx context.Context, sess Session) (string, string) {
	switch getScalarInt(ctx, sess, oidHwHrpLocalState, 1, 10) {
	case 1:
		return "master", "HRP-M"
	case 2:
		return "backup", "HRP-S"
	default:
		return "", ""
	}
}

func (huaweiDriver) ReadWirelessAPs(ctx context.Context, sess Session) []biz.WirelessAP {
	byMAC := map[string]*biz.WirelessAP{}
	get := func(mac string) *biz.WirelessAP {
		a := byMAC[mac]
		if a == nil {
			a = &biz.WirelessAP{MAC: mac, Status: "online", Channel2G: 6, Channel5G: 149}
			byMAC[mac] = a
		}
		return a
	}
	walkAP := func(oid string, fn func(a *biz.WirelessAP, p PDU)) {
		pdus, err := sess.Walk(ctx, oid)
		if err != nil {
			return
		}
		for _, p := range pdus {
			parts := strings.Split(suffix(p.OID, oid), ".")
			if len(parts) < 6 {
				continue
			}
			mac := oidPartsToMAC(parts[len(parts)-6:])
			if !biz.ValidEndpointMAC(mac) {
				continue
			}
			fn(get(mac), p)
		}
	}
	walkAP(oidHwWlanApName, func(a *biz.WirelessAP, p PDU) { a.Name = pduString(p) })
	if len(byMAC) == 0 {
		return nil
	}
	walkAP(oidHwWlanApGroup, func(a *biz.WirelessAP, p PDU) { a.GroupName = pduString(p) })
	walkAP(oidHwWlanApModel, func(a *biz.WirelessAP, p PDU) { a.Model = pduString(p) })
	walkAP(oidHwWlanApSerial, func(a *biz.WirelessAP, p PDU) { a.Serial = pduString(p) })
	walkAP(oidHwWlanApIP, func(a *biz.WirelessAP, p PDU) { a.IP = pduIPv4(p) })
	walkAP(oidHwWlanApOnlineUsers, func(a *biz.WirelessAP, p PDU) { a.ClientCount = int(pduInt64(p)) })
	walkAP(oidHwWlanApUpTime, func(a *biz.WirelessAP, p PDU) { a.UptimeSecs = pduInt64(p) })
	walkAP(oidHwWlanApRunStatus, func(a *biz.WirelessAP, p PDU) {
		switch pduInt64(p) {
		case 8, 1:
			a.Status = "online"
		case 4:
			a.Status = "fault"
		default:
			a.Status = "offline"
		}
	})
	out := make([]biz.WirelessAP, 0, len(byMAC))
	for _, a := range byMAC {
		out = append(out, *a)
	}
	return out
}
