package snmpx

import (
	"context"
	"net"
	"strconv"
	"strings"

	"hoptrace/internal/biz"
)

const (
	// CISCO-PROCESS-MIB (企业号 9)
	oidCiscoCPU1mRev = "1.3.6.1.4.1.9.9.109.1.1.1.1.7"
	oidCiscoCPU5sRev = "1.3.6.1.4.1.9.9.109.1.1.1.1.6"
	oidCiscoCPU1mOld = "1.3.6.1.4.1.9.9.109.1.1.1.1.4"

	// CISCO-MEMORY-POOL-MIB
	oidCiscoMemPoolUsed = "1.3.6.1.4.1.9.9.48.1.1.1.5"
	oidCiscoMemPoolFree = "1.3.6.1.4.1.9.9.48.1.1.1.6"

	// CISCO-ENVMON-MIB (温度)
	oidCiscoEnvTempValue = "1.3.6.1.4.1.9.9.13.1.3.1.3"

	// CISCO-CDP-MIB (未开启 LLDP 的老旧 Cisco 邻居发现兜底)
	oidCdpCacheAddress      = "1.3.6.1.4.1.9.9.23.1.2.1.1.4"
	oidCdpCacheVersion      = "1.3.6.1.4.1.9.9.23.1.2.1.1.5"
	oidCdpCacheDeviceID     = "1.3.6.1.4.1.9.9.23.1.2.1.1.6"
	oidCdpCacheDevicePort   = "1.3.6.1.4.1.9.9.23.1.2.1.1.7"
	oidCdpCachePlatform     = "1.3.6.1.4.1.9.9.23.1.2.1.1.8"

	// CISCO-VTP-MIB (活跃 VLAN 列表,用于 Per-VLAN BRIDGE-MIB MAC 表采集)
	oidVtpVlanState = "1.3.6.1.4.1.9.9.46.1.3.1.1.2"
)

type ciscoDriver struct{ baseDriver }

func (ciscoDriver) Name() string { return "Cisco" }

func (ciscoDriver) Capabilities() DriverCapabilities {
	return DriverCapabilities{
		CDP:        true,
		PerVLANFDB: true,
	}
}

func (ciscoDriver) Match(sys biz.SysInfo) bool {
	if hasEnterprisePrefix(sys.ObjectID, "9") {
		return true
	}
	lower := strings.ToLower(sys.Descr)
	return strings.Contains(lower, "cisco") || strings.Contains(lower, "nx-os")
}

func (ciscoDriver) ReadHealth(ctx context.Context, sess Session) (cpu, mem, temp int) {
	cpu = walkMaxInt(ctx, sess, oidCiscoCPU1mRev, 0, 100)
	if cpu < 0 {
		cpu = walkMaxInt(ctx, sess, oidCiscoCPU5sRev, 0, 100)
	}
	if cpu < 0 {
		cpu = walkMaxInt(ctx, sess, oidCiscoCPU1mOld, 0, 100)
	}
	mem = readCiscoMemoryPool(ctx, sess)
	temp = walkMaxInt(ctx, sess, oidCiscoEnvTempValue, 0, 120)
	return cpu, mem, temp
}

func readCiscoMemoryPool(ctx context.Context, sess Session) int {
	usedMap := map[string]int64{}
	if pdus, err := sess.Walk(ctx, oidCiscoMemPoolUsed); err == nil {
		for _, p := range pdus {
			usedMap[suffix(p.OID, oidCiscoMemPoolUsed)] = pduInt64(p)
		}
	}
	if len(usedMap) == 0 {
		return -1
	}
	best := -1
	if pdus, err := sess.Walk(ctx, oidCiscoMemPoolFree); err == nil {
		for _, p := range pdus {
			idx := suffix(p.OID, oidCiscoMemPoolFree)
			used, ok := usedMap[idx]
			if !ok {
				continue
			}
			free := pduInt64(p)
			total := used + free
			if total <= 0 {
				continue
			}
			pct := int(used * 100 / total)
			if pct > best && pct <= 100 {
				best = pct
			}
		}
	}
	return best
}

func (ciscoDriver) NormalizeInterface(it *biz.Interface) {
	lower := strings.ToLower(strings.TrimSpace(it.Name))
	if strings.HasPrefix(lower, "port-channel") || isLagPrefixWithDigit(lower, "po") {
		it.IfType = 161
	}
}

// ReadExtraNeighbors 通过 CISCO-CDP-MIB 补充未开启 LLDP 的思科设备邻居。
func (ciscoDriver) ReadExtraNeighbors(ctx context.Context, sess Session, _ []*biz.Interface) []*biz.Neighbor {
	devPdus, err := sess.Walk(ctx, oidCdpCacheDeviceID)
	if err != nil || len(devPdus) == 0 {
		return nil
	}
	byKey := map[string]*biz.Neighbor{}
	for _, p := range devPdus {
		suf := suffix(p.OID, oidCdpCacheDeviceID)
		parts := strings.Split(suf, ".")
		if len(parts) < 2 {
			continue
		}
		ifIdx, err := strconv.Atoi(parts[0])
		if err != nil || ifIdx <= 0 {
			continue
		}
		devID := pduString(p)
		byKey[suf] = &biz.Neighbor{
			LocalIfIndex:  ifIdx,
			RemChassisID:  devID,
			RemChassisSub: 7,
			RemSysName:    devID,
			RemCaps:       0x20,
		}
	}
	walkCDP := func(oid string, fn func(n *biz.Neighbor, p PDU)) {
		pdus, err := sess.Walk(ctx, oid)
		if err != nil {
			return
		}
		for _, p := range pdus {
			if n := byKey[suffix(p.OID, oid)]; n != nil {
				fn(n, p)
			}
		}
	}
	walkCDP(oidCdpCacheDevicePort, func(n *biz.Neighbor, p PDU) {
		n.RemPortID = pduString(p)
		n.RemPortDesc = n.RemPortID
		n.RemPortSub = 5
	})
	walkCDP(oidCdpCachePlatform, func(n *biz.Neighbor, p PDU) { n.RemSysDescr = pduString(p) })
	walkCDP(oidCdpCacheVersion, func(n *biz.Neighbor, p PDU) {
		if n.RemSysDescr == "" {
			n.RemSysDescr = pduString(p)
		}
	})
	walkCDP(oidCdpCacheAddress, func(n *biz.Neighbor, p PDU) {
		if b := pduBytes(p); len(b) == 4 {
			ip := net.IPv4(b[0], b[1], b[2], b[3]).String()
			if biz.ValidEndpointIP(ip) {
				n.RemMgmtIP = ip
			}
		}
	})
	out := make([]*biz.Neighbor, 0, len(byKey))
	for _, n := range byKey {
		out = append(out, n)
	}
	return out
}

// ReadPerVLANFDB 通过 CISCO-VTP-MIB 发现活跃 VLAN 并按 community@vlan / contextName 采集各 VLAN MAC 表。
func (ciscoDriver) ReadPerVLANFDB(ctx context.Context, sess Session, dialer Dialer, t biz.Target) []biz.FdbEntry {
	vd, ok := dialer.(VLANContextDialer)
	if !ok {
		return nil
	}
	vPdus, err := sess.Walk(ctx, oidVtpVlanState)
	if err != nil || len(vPdus) == 0 {
		return nil
	}
	var vlans []int
	for _, p := range vPdus {
		if pduInt64(p) != 1 { // operational(1)
			continue
		}
		parts := strings.Split(suffix(p.OID, oidVtpVlanState), ".")
		vid, err := strconv.Atoi(parts[len(parts)-1])
		if err != nil || vid <= 1 || vid >= 1002 && vid <= 1005 {
			continue
		}
		vlans = append(vlans, vid)
		if len(vlans) >= 64 {
			break
		}
	}
	var out []biz.FdbEntry
	for _, vid := range vlans {
		if ctx.Err() != nil {
			break
		}
		vSess, err := vd.DialVLAN(ctx, t, vid)
		if err != nil {
			continue
		}
		entries := readSingleVLANBridgeFDB(ctx, vSess, vid)
		_ = vSess.Close()
		out = append(out, entries...)
	}
	return out
}

func readSingleVLANBridgeFDB(ctx context.Context, sess Session, vlan int) []biz.FdbEntry {
	portToIf := map[int]int{}
	if pdus, err := sess.Walk(ctx, oidDot1dBasePortIfIndex); err == nil {
		for _, p := range pdus {
			if bp, err := strconv.Atoi(suffix(p.OID, oidDot1dBasePortIfIndex)); err == nil {
				portToIf[bp] = int(pduInt64(p))
			}
		}
	}
	dPorts, err := sess.Walk(ctx, oidDot1dTpFdbPort)
	if err != nil || len(dPorts) == 0 {
		return nil
	}
	var out []biz.FdbEntry
	for _, p := range dPorts {
		parts := strings.Split(suffix(p.OID, oidDot1dTpFdbPort), ".")
		if len(parts) != 6 {
			continue
		}
		mac := oidPartsToMAC(parts)
		if !biz.ValidEndpointMAC(mac) {
			continue
		}
		bp := int(pduInt64(p))
		ifIdx := portToIf[bp]
		if ifIdx == 0 {
			ifIdx = bp
		}
		if ifIdx > 0 {
			out = append(out, biz.FdbEntry{MAC: mac, VLAN: vlan, IfIndex: ifIdx})
		}
	}
	return out
}
