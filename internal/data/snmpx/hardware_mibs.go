package snmpx

import (
	"context"
	"fmt"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"

	"hoptrace/internal/biz"
)

// readSTPAndPVID 读取标准 BRIDGE-MIB 生成树端口状态与 Q-BRIDGE-MIB PVID 并写回接口列表。
func readSTPAndPVID(ctx context.Context, sess Session, ifs []*biz.Interface) {
	if len(ifs) == 0 {
		return
	}
	ifMap := make(map[int]*biz.Interface, len(ifs))
	for _, it := range ifs {
		ifMap[it.IfIndex] = it
	}

	portToIf := map[int]int{}
	if pdus, err := sess.Walk(ctx, oidDot1dBasePortIfIndex); err == nil {
		for _, p := range pdus {
			if bp, err := strconv.Atoi(suffix(p.OID, oidDot1dBasePortIfIndex)); err == nil {
				portToIf[bp] = int(pduInt64(p))
			}
		}
	}

	if pdus, err := sess.Walk(ctx, oidDot1qPvid); err == nil {
		for _, p := range pdus {
			bp, err := strconv.Atoi(suffix(p.OID, oidDot1qPvid))
			if err != nil {
				continue
			}
			ifIdx := portToIf[bp]
			if ifIdx == 0 {
				ifIdx = bp
			}
			if it := ifMap[ifIdx]; it != nil {
				if v := int(pduInt64(p)); v >= 1 && v <= 4094 {
					it.PVID = v
				}
			}
		}
	}

	if pdus, err := sess.Walk(ctx, oidDot1dStpPortState); err == nil {
		for _, p := range pdus {
			bp, err := strconv.Atoi(suffix(p.OID, oidDot1dStpPortState))
			if err != nil {
				continue
			}
			ifIdx := portToIf[bp]
			if ifIdx == 0 {
				ifIdx = bp
			}
			it := ifMap[ifIdx]
			if it == nil {
				continue
			}
			switch pduInt64(p) {
			case 1:
				it.STPState = "disabled"
			case 2:
				it.STPState = "blocking"
			case 3:
				it.STPState = "listening"
			case 4:
				it.STPState = "learning"
			case 5:
				it.STPState = "forwarding"
			case 6:
				it.STPState = "broken"
			}
		}
	}
}

// readPoE 读取标准 POWER-ETHERNET-MIB (RFC 3621) 整机预算/功耗与端口供电状态,并融合厂商毫瓦级单口功率。
func readPoE(ctx context.Context, sess Session, drv VendorDriver, ifs []*biz.Interface) (budgetW, usedW int) {
	if pdus, err := sess.Walk(ctx, oidPethMainPsePower); err == nil {
		for _, p := range pdus {
			if v := int(pduInt64(p)); v > 0 && v <= 50000 {
				budgetW += v
			}
		}
	}
	if pdus, err := sess.Walk(ctx, oidPethMainPseConsumption); err == nil {
		for _, p := range pdus {
			if v := int(pduInt64(p)); v >= 0 && v <= 50000 {
				usedW += v
			}
		}
	}

	if len(ifs) == 0 {
		return budgetW, usedW
	}
	ifMap := make(map[int]*biz.Interface, len(ifs))
	for _, it := range ifs {
		ifMap[it.IfIndex] = it
	}

	// pethPsePortDetectionStatus 索引: groupIndex.portIndex
	if pdus, err := sess.Walk(ctx, oidPethPsePortDetectionStatus); err == nil {
		for _, p := range pdus {
			parts := strings.Split(suffix(p.OID, oidPethPsePortDetectionStatus), ".")
			if len(parts) < 2 {
				continue
			}
			pIdx, err := strconv.Atoi(parts[len(parts)-1])
			if err != nil {
				continue
			}
			it := ifMap[pIdx]
			if it == nil {
				continue
			}
			switch pduInt64(p) {
			case 1:
				it.PoeStatus = "disabled"
			case 2:
				it.PoeStatus = "searching"
			case 3:
				it.PoeStatus = "delivering"
			case 4, 5, 6:
				it.PoeStatus = "fault"
			}
		}
	}

	if drv != nil && drv.Capabilities().PoEPower {
		sumW := 0.0
		for ifIdx, watts := range drv.ReadPortPoEWatts(ctx, sess) {
			if it := ifMap[ifIdx]; it != nil && watts >= 0 {
				it.PoePowerW = math.Round(watts*10) / 10
				if watts > 0 && it.PoeStatus == "" {
					it.PoeStatus = "delivering"
				}
				sumW += watts
			}
		}
		if usedW == 0 && sumW > 0 {
			usedW = int(math.Round(sumW))
		}
	}
	return budgetW, usedW
}

// readOpticalDOM 读取光模块 DOM/DDM 诊断参数并合并到对应接口。
// 优先按 entPhysicalName 对应接口名匹配(适配华为框式交换机 S9306/S9312)，否则回退按 ifIndex 匹配。
func readOpticalDOM(ctx context.Context, sess Session, drv VendorDriver, ifs []*biz.Interface) {
	if drv == nil || !drv.Capabilities().OpticalDOM || len(ifs) == 0 {
		return
	}
	domMap := drv.ReadOpticalDOM(ctx, sess)
	if len(domMap) == 0 {
		return
	}
	byName := make(map[string]PortOpticalDOM, len(domMap))
	for _, dom := range domMap {
		if key := strings.ToLower(strings.TrimSpace(dom.PortName)); key != "" {
			byName[key] = dom
		}
	}
	for _, it := range ifs {
		var dom PortOpticalDOM
		var ok bool
		if nameKey := strings.ToLower(strings.TrimSpace(it.Name)); nameKey != "" {
			dom, ok = byName[nameKey]
		}
		if !ok {
			dom, ok = domMap[it.IfIndex]
		}
		if ok {
			it.OpticalPresent = true
			it.OpticalRxDbm = math.Round(dom.RxDbm*100) / 100
			it.OpticalTxDbm = math.Round(dom.TxDbm*100) / 100
			it.OpticalTempC = math.Round(dom.TempC*10) / 10
			it.OpticalBiasMa = math.Round(dom.BiasMa*10) / 10
			it.OpticalSerial = dom.Serial
			it.OpticalModel = dom.Model
		}
	}
}

// readRoutesAndVRRP 读取标准 ipRouteTable 三层路由表及 VRRP-MIB 双机热备状态。
func readRoutesAndVRRP(ctx context.Context, sess Session, drv VendorDriver, ifs []*biz.Interface) ([]biz.RouteEntry, []biz.VrrpGroup, string, string) {
	ifNameByIdx := make(map[int]string, len(ifs))
	for _, it := range ifs {
		ifNameByIdx[it.IfIndex] = it.Name
	}

	// 1. VRRP 备份组 (vrrpOperTable 索引: ifIndex.vrId)
	type vKey struct {
		ifIdx int
		vrid  int
	}
	vMap := map[vKey]*biz.VrrpGroup{}
	getV := func(suf string) *biz.VrrpGroup {
		parts := strings.Split(suf, ".")
		if len(parts) != 2 {
			return nil
		}
		ifIdx, err1 := strconv.Atoi(parts[0])
		vrid, err2 := strconv.Atoi(parts[1])
		if err1 != nil || err2 != nil {
			return nil
		}
		k := vKey{ifIdx, vrid}
		v := vMap[k]
		if v == nil {
			v = &biz.VrrpGroup{VRID: vrid, IfIndex: ifIdx, IfName: ifNameByIdx[ifIdx]}
			vMap[k] = v
		}
		return v
	}
	if pdus, err := sess.Walk(ctx, oidVrrpOperState); err == nil && len(pdus) > 0 {
		for _, p := range pdus {
			if v := getV(suffix(p.OID, oidVrrpOperState)); v != nil {
				switch pduInt64(p) {
				case 3:
					v.State = "master"
				case 2:
					v.State = "backup"
				default:
					v.State = "initialize"
				}
			}
		}
		if priPdus, err := sess.Walk(ctx, oidVrrpOperPriority); err == nil {
			for _, p := range priPdus {
				if v := getV(suffix(p.OID, oidVrrpOperPriority)); v != nil {
					v.Priority = int(pduInt64(p))
				}
			}
		}
		if ipPdus, err := sess.Walk(ctx, oidVrrpOperPrimaryIP); err == nil {
			for _, p := range ipPdus {
				if v := getV(suffix(p.OID, oidVrrpOperPrimaryIP)); v != nil {
					v.VirtualIP = pduIPv4(p)
				}
			}
		}
	}

	var vrrps []biz.VrrpGroup
	haRole, haGroup := "", ""
	for _, v := range vMap {
		vrrps = append(vrrps, *v)
		if v.State == "master" {
			haRole = "master"
			haGroup = fmt.Sprintf("VRID %d", v.VRID)
		} else if v.State == "backup" && haRole == "" {
			haRole = "backup"
			haGroup = fmt.Sprintf("VRID %d", v.VRID)
		}
	}
	sort.Slice(vrrps, func(i, j int) bool { return vrrps[i].VRID < vrrps[j].VRID })

	if haRole == "" && drv != nil && drv.Capabilities().HASync {
		haRole, haGroup = drv.ReadHAState(ctx, sess)
	}

	// 2. 标准 RFC1213 ipRouteTable (索引为目标网络 IPv4 点分十进制)
	rMap := map[string]*biz.RouteEntry{}
	masks := map[string]string{}
	if pdus, err := sess.Walk(ctx, oidIpRouteDest); err == nil && len(pdus) > 0 {
		for _, p := range pdus {
			idx := suffix(p.OID, oidIpRouteDest)
			dest := pduIPv4(p)
			if dest == "" {
				dest = idx
			}
			if net.ParseIP(dest) != nil {
				rMap[idx] = &biz.RouteEntry{DestCIDR: dest, Protocol: "static"}
			}
		}
		if mPdus, err := sess.Walk(ctx, oidIpRouteMask); err == nil {
			for _, p := range mPdus {
				masks[suffix(p.OID, oidIpRouteMask)] = pduIPv4(p)
			}
		}
		if nhPdus, err := sess.Walk(ctx, oidIpRouteNextHop); err == nil {
			for _, p := range nhPdus {
				if r := rMap[suffix(p.OID, oidIpRouteNextHop)]; r != nil {
					r.NextHop = pduIPv4(p)
				}
			}
		}
		if ifPdus, err := sess.Walk(ctx, oidIpRouteIfIndex); err == nil {
			for _, p := range ifPdus {
				if r := rMap[suffix(p.OID, oidIpRouteIfIndex)]; r != nil {
					r.IfIndex = int(pduInt64(p))
					r.IfName = ifNameByIdx[r.IfIndex]
				}
			}
		}
		if mtPdus, err := sess.Walk(ctx, oidIpRouteMetric1); err == nil {
			for _, p := range mtPdus {
				if r := rMap[suffix(p.OID, oidIpRouteMetric1)]; r != nil {
					if m := int(pduInt64(p)); m >= 0 {
						r.Metric = m
					}
				}
			}
		}
		if prPdus, err := sess.Walk(ctx, oidIpRouteProto); err == nil {
			for _, p := range prPdus {
				if r := rMap[suffix(p.OID, oidIpRouteProto)]; r != nil {
					switch pduInt64(p) {
					case 2:
						r.Protocol = "connected"
					case 3:
						r.Protocol = "static"
					case 13:
						r.Protocol = "ospf"
					case 14:
						r.Protocol = "bgp"
					default:
						r.Protocol = "dynamic"
					}
				}
			}
		}
	}

	routes := make([]biz.RouteEntry, 0, len(rMap))
	for idx, r := range rMap {
		prefixLen := 32
		if m := net.ParseIP(masks[idx]); m != nil {
			if v4 := m.To4(); v4 != nil {
				ones, _ := net.IPMask(v4).Size()
				prefixLen = ones
			}
		} else if r.DestCIDR == "0.0.0.0" {
			prefixLen = 0
		}
		r.DestCIDR = fmt.Sprintf("%s/%d", r.DestCIDR, prefixLen)
		routes = append(routes, *r)
	}
	sort.Slice(routes, func(i, j int) bool { return routes[i].DestCIDR < routes[j].DestCIDR })
	return routes, vrrps, haRole, haGroup
}

func pduIPv4(p PDU) string {
	if b := pduBytes(p); len(b) == 4 {
		return net.IPv4(b[0], b[1], b[2], b[3]).String()
	}
	s := pduString(p)
	if ip := net.ParseIP(s); ip != nil && ip.To4() != nil {
		return ip.To4().String()
	}
	return ""
}
