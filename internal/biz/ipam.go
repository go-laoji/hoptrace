package biz

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"net"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"hoptrace/internal/pkg/oui"
)

// ManagedSubnet 用户自定义规划子网。
type ManagedSubnet struct {
	ID          uint
	CIDR        string
	Name        string
	VLAN        int
	Site        string
	Gateway     string
	DhcpStart   string
	DhcpEnd     string
	Description string
	CreatedAt   time.Time
}

// IPReservation 子网静态保留 IP (网关/VIP/打印机/静态分配)。
type IPReservation struct {
	ID        uint
	CIDR      string
	IP        string
	Kind      string // gateway / vip / static / printer / reserved
	Hostname  string
	MAC       string
	Owner     string
	Remark    string
	CreatedAt time.Time
}

// IPBinding IP-MAC-Port 基线合规绑定。
type IPBinding struct {
	ID              uint
	IP              string
	MAC             string
	DeviceID        uint
	DeviceName      string
	IfIndex         int
	IfName          string
	Site            string
	Owner           string
	Remark          string
	AutoBlock       bool
	Status          string // compliant / violated / offline
	ViolationDetail string
	CreatedAt       time.Time
}

// IPHistoryEntry 单 IP 历史 MAC/终端使用轨迹。
type IPHistoryEntry struct {
	ID           uint
	IP           string
	MAC          string
	EndpointName string
	DeviceID     uint
	DeviceName   string
	IfName       string
	FirstSeen    time.Time
	LastSeen     time.Time
}

// SubnetScanResult 子网主动 Ping 扫描结果。
type SubnetScanResult struct {
	CIDR         string
	Probed       int
	Alive        int
	AliveIPs     []string
	NewlySeenIPs []string
	ScannedAt    time.Time
}

// SubnetSummary 子网 IPAM 统计。
type SubnetSummary struct {
	ID            uint
	CIDR          string
	Name          string
	VLAN          int
	Site          string
	Gateway       string
	DhcpStart     string
	DhcpEnd       string
	Description   string
	Managed       bool
	TotalHosts    int
	UsedHosts     int
	FreeHosts     int
	ReservedHosts int
	UsagePct      float64
	ConflictCount int
	GatewayDevice string
}

// IPLease 单个 IP 的分配、保留、Ping 存活与合规状态。
type IPLease struct {
	IP              string
	Used            bool
	MAC             string
	MACs            []string
	Conflict        bool
	Vendor          string
	EndpointName    string
	DeviceName      string
	IfName          string
	Reserved        bool
	ReservationKind string
	ReservationNote string
	PingAlive       bool
	Compliance      string // "" / compliant / violated
}

// SubnetDetail 子网明细。
type SubnetDetail struct {
	Summary SubnetSummary
	Leases  []IPLease
}

// NetworkAnomaly 网络异常(IP 冲突 / 私接小交换机 / MAC 多口漂移 / 合规违例)。
type NetworkAnomaly struct {
	Kind       string // ip_conflict / suspect_hub / mac_flap / binding_violation
	Severity   string
	Target     string
	Detail     string
	DeviceID   uint
	DeviceName string
	IfName     string
}

// IpamRepo IPAM 持久化仓储接口。
type IpamRepo interface {
	ListSubnets(ctx context.Context) ([]*ManagedSubnet, error)
	GetSubnetByCIDR(ctx context.Context, cidr string) (*ManagedSubnet, error)
	SaveSubnet(ctx context.Context, s *ManagedSubnet) (*ManagedSubnet, error)
	DeleteSubnet(ctx context.Context, id uint) error
	ListReservations(ctx context.Context, cidr string) ([]*IPReservation, error)
	SaveReservation(ctx context.Context, r *IPReservation) (*IPReservation, error)
	DeleteReservation(ctx context.Context, id uint) error
	ListBindings(ctx context.Context, site, keyword string) ([]*IPBinding, error)
	SaveBinding(ctx context.Context, b *IPBinding) (*IPBinding, error)
	DeleteBinding(ctx context.Context, id uint) error
	ListHistory(ctx context.Context, ip string) ([]*IPHistoryEntry, error)
	RecordHistory(ctx context.Context, entries []*IPHistoryEntry) error
}

// IpamUsecase IP 地址管理与异常检测。
type IpamUsecase struct {
	repo      IpamRepo
	devices   DeviceRepo
	endpoints EndpointRepo
	opts      Options

	scanMu    sync.RWMutex
	scanAlive map[string]map[string]bool // cidr -> set[ip]
}

func NewIpamUsecase(repo IpamRepo, devices DeviceRepo, endpoints EndpointRepo, opts Options) *IpamUsecase {
	return &IpamUsecase{
		repo:      repo,
		devices:   devices,
		endpoints: endpoints,
		opts:      opts.withDefaults(),
		scanAlive: map[string]map[string]bool{},
	}
}

func cidrHostCount(ipNet *net.IPNet) int {
	ones, bits := ipNet.Mask.Size()
	if bits-ones <= 1 {
		return 1
	}
	if bits-ones >= 20 {
		return 1<<20 - 2
	}
	return int(uint32(1)<<uint(bits-ones)) - 2
}

// buildDeviceMACIndex 构建「设备 MAC -> DeviceID」映射，
// 包含设备底盘 MAC、物理/聚合接口 MAC，以及设备自身 ARP 表中其自有 IP 对应的三层/Vlanif MAC。
// 排除 VRRP/HSRP 等虚拟网关 MAC。
func buildDeviceMACIndex(devs []*Device, ifs []*Interface, arps []ArpEntry) map[string]uint {
	macToDev := make(map[string]uint, len(devs)+len(ifs))
	devOwnIP := make(map[uint]map[string]bool, len(devs))
	for _, d := range devs {
		if m := NormalizeMAC(d.ChassisMAC); ValidEndpointMAC(m) && !isVirtualRouterMAC(m) {
			macToDev[m] = d.ID
		}
		if !d.Managed {
			continue
		}
		own := map[string]bool{}
		if d.MgmtIP != "" {
			own[d.MgmtIP] = true
		}
		for _, ip := range d.IPs {
			if ip != "" {
				own[ip] = true
			}
		}
		if len(own) > 0 {
			devOwnIP[d.ID] = own
		}
	}
	for _, it := range ifs {
		if m := NormalizeMAC(it.MAC); ValidEndpointMAC(m) && !isVirtualRouterMAC(m) {
			macToDev[m] = it.DeviceID
		}
	}
	// 仅当设备自身 ARP 表中对其自有 IP 仅有唯一一个非虚拟 MAC 时，
	// 才将该 MAC 归属给该设备（避免同设备被终端欺骗网关 IP 时将伪造 MAC 误归属给设备）。
	type devIPKey struct {
		devID uint
		ip    string
	}
	localMACs := map[devIPKey]map[string]bool{}
	for _, a := range arps {
		if own := devOwnIP[a.DeviceID]; own != nil && own[a.IP] {
			if m := NormalizeMAC(a.MAC); ValidEndpointMAC(m) && !isVirtualRouterMAC(m) {
				k := devIPKey{a.DeviceID, a.IP}
				if localMACs[k] == nil {
					localMACs[k] = map[string]bool{}
				}
				localMACs[k][m] = true
			}
		}
	}
	for k, mset := range localMACs {
		if len(mset) == 1 {
			for m := range mset {
				macToDev[m] = k.devID
			}
		}
	}
	return macToDev
}

// isIPConflict 判断同一 IP 关联的一组 MAC 是否构成真实 IP 冲突：
// 1. 忽略 VRRP/HSRP 虚拟网关 MAC 与无效 MAC；
// 2. 剩余有效 MAC 不足 2 个时不构成冲突；
// 3. 若所有剩余有效 MAC 均归属于同一台设备（如核心交换机底盘 MAC 与其多 Vlanif/三层接口 MAC），不构成冲突。
func isIPConflict(mset map[string]bool, macToDev map[string]uint) bool {
	real := make([]string, 0, len(mset))
	for m := range mset {
		if !ValidEndpointMAC(m) || isVirtualRouterMAC(m) {
			continue
		}
		real = append(real, m)
	}
	if len(real) <= 1 {
		return false
	}
	var singleDev uint
	for i, m := range real {
		devID := macToDev[m]
		if devID == 0 {
			return true
		}
		if i == 0 {
			singleDev = devID
		} else if devID != singleDev {
			return true
		}
	}
	return false
}

// collectIPMACs 汇总全网（或指定网段内）IP -> MAC 集合与网关设备名。
// 优先采用 ARP 中采集到的真实接口/Vlanif MAC；仅当某设备 IP 未出现在 ARP 中时，才回退填充其 ChassisMAC，
// 避免核心交换机多 Vlanif 网关因 Vlanif MAC 与底盘 MAC 不同而被误判为 IP 冲突。
func collectIPMACs(devs []*Device, arps []ArpEntry, filterNet *net.IPNet) (map[string]map[string]bool, map[string]string) {
	ipMACs := map[string]map[string]bool{}
	ipVirtMACs := map[string]map[string]bool{}
	ipGateway := map[string]string{}
	hasARP := map[string]bool{}

	inScope := func(ip string) bool {
		if !ValidEndpointIP(ip) {
			return false
		}
		if filterNet != nil {
			p := net.ParseIP(ip)
			return p != nil && filterNet.Contains(p)
		}
		return true
	}

	for _, a := range arps {
		if !inScope(a.IP) {
			continue
		}
		m := NormalizeMAC(a.MAC)
		if !ValidEndpointMAC(m) {
			continue
		}
		if isVirtualRouterMAC(m) {
			if ipVirtMACs[a.IP] == nil {
				ipVirtMACs[a.IP] = map[string]bool{}
			}
			ipVirtMACs[a.IP][m] = true
			continue
		}
		if ipMACs[a.IP] == nil {
			ipMACs[a.IP] = map[string]bool{}
		}
		ipMACs[a.IP][m] = true
		hasARP[a.IP] = true
	}
	for ip, vset := range ipVirtMACs {
		if !hasARP[ip] {
			ipMACs[ip] = vset
			hasARP[ip] = true
		}
	}

	for _, d := range devs {
		for _, ip := range append([]string{d.MgmtIP}, d.IPs...) {
			if !inScope(ip) {
				continue
			}
			if ipGateway[ip] == "" && (d.Role == RoleCore || d.Role == RoleFirewall || d.Role == RoleRouter) {
				ipGateway[ip] = d.Name
			}
			if ipMACs[ip] == nil {
				ipMACs[ip] = map[string]bool{}
			}
			if !hasARP[ip] {
				if m := NormalizeMAC(d.ChassisMAC); ValidEndpointMAC(m) {
					ipMACs[ip][m] = true
				}
			}
		}
	}
	return ipMACs, ipGateway
}

// ListSubnets 合并用户规划子网(支持任意 CIDR)与自动发现的 /24 子网。
func (uc *IpamUsecase) ListSubnets(ctx context.Context) ([]SubnetSummary, error) {
	devs, err := uc.devices.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	ifs, _ := uc.devices.ListAllInterfaces(ctx)
	arps, err := uc.endpoints.ListArp(ctx)
	if err != nil {
		return nil, err
	}
	var managed []*ManagedSubnet
	var reservations []*IPReservation
	if uc.repo != nil {
		managed, _ = uc.repo.ListSubnets(ctx)
		reservations, _ = uc.repo.ListReservations(ctx, "")
	}

	// 收集全网 ip -> set[mac] 以及网关设备候选
	ipMACs, ipGateway := collectIPMACs(devs, arps, nil)
	macToDev := buildDeviceMACIndex(devs, ifs, arps)

	// 按 CIDR 统计保留数
	resByCIDR := map[string]int{}
	resIPs := make([]string, 0, len(reservations))
	for _, r := range reservations {
		resByCIDR[r.CIDR]++
		resIPs = append(resIPs, r.IP)
	}

	type parsedManaged struct {
		s   *ManagedSubnet
		net *net.IPNet
	}
	var managedParsed []parsedManaged
	for _, s := range managed {
		if _, ipNet, err := net.ParseCIDR(s.CIDR); err == nil {
			managedParsed = append(managedParsed, parsedManaged{s: s, net: ipNet})
		}
	}

	coveredIPs := map[string]bool{}
	var out []SubnetSummary

	for _, pm := range managedParsed {
		if pm.s.Site != "" && !SiteAllowed(ctx, pm.s.Site) {
			continue
		}
		total := cidrHostCount(pm.net)
		used, conflicts, reserved := 0, 0, 0
		gw := pm.s.Gateway
		for ipStr, mset := range ipMACs {
			p := net.ParseIP(ipStr)
			if p != nil && pm.net.Contains(p) {
				coveredIPs[ipStr] = true
				used++
				if isIPConflict(mset, macToDev) {
					conflicts++
				}
				if gw == "" && ipGateway[ipStr] != "" {
					gw = ipGateway[ipStr]
				}
			}
		}
		for _, rip := range resIPs {
			if p := net.ParseIP(rip); p != nil && pm.net.Contains(p) {
				reserved++
			}
		}
		free := total - used
		if free < 0 {
			free = 0
		}
		pct := 0.0
		if total > 0 {
			pct = math.Round(float64(used)*1000/float64(total)) / 10
		}
		out = append(out, SubnetSummary{
			ID:            pm.s.ID,
			CIDR:          pm.s.CIDR,
			Name:          pm.s.Name,
			VLAN:          pm.s.VLAN,
			Site:          pm.s.Site,
			Gateway:       pm.s.Gateway,
			DhcpStart:     pm.s.DhcpStart,
			DhcpEnd:       pm.s.DhcpEnd,
			Description:   pm.s.Description,
			Managed:       true,
			TotalHosts:    total,
			UsedHosts:     used,
			FreeHosts:     free,
			ReservedHosts: reserved,
			UsagePct:      pct,
			ConflictCount: conflicts,
			GatewayDevice: gw,
		})
	}

	// 未被规划子网覆盖的 IP 自动按 /24 聚合
	type bucket struct {
		gw  string
		ips map[string]map[string]bool
	}
	buckets := map[string]*bucket{}
	for ipStr, mset := range ipMACs {
		if coveredIPs[ipStr] {
			continue
		}
		cidr := ipv4To24(ipStr)
		if cidr == "" {
			continue
		}
		b := buckets[cidr]
		if b == nil {
			b = &bucket{ips: map[string]map[string]bool{}}
			buckets[cidr] = b
		}
		if b.gw == "" && ipGateway[ipStr] != "" {
			b.gw = ipGateway[ipStr]
		}
		b.ips[ipStr] = mset
	}
	for cidr, b := range buckets {
		const total = 254
		used := len(b.ips)
		conflicts := 0
		for _, macs := range b.ips {
			if isIPConflict(macs, macToDev) {
				conflicts++
			}
		}
		free := total - used
		if free < 0 {
			free = 0
		}
		pct := math.Round(float64(used)*1000/float64(total)) / 10
		out = append(out, SubnetSummary{
			CIDR:          cidr,
			TotalHosts:    total,
			UsedHosts:     used,
			FreeHosts:     free,
			ReservedHosts: resByCIDR[cidr],
			UsagePct:      pct,
			ConflictCount: conflicts,
			GatewayDevice: b.gw,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Managed != out[j].Managed {
			return out[i].Managed
		}
		return out[i].CIDR < out[j].CIDR
	})
	return out, nil
}

// GetSubnetDetail 返回指定子网内主机 IP 的分配、保留、Ping 存活与合规绑定状态。
func (uc *IpamUsecase) GetSubnetDetail(ctx context.Context, cidr string) (*SubnetDetail, error) {
	cidr = strings.TrimSpace(cidr)
	ip, ipNet, err := net.ParseCIDR(cidr)
	if err != nil || ip.To4() == nil {
		return nil, ErrSubnetInvalid
	}
	normCIDR := ipNet.String()
	arps, err := uc.endpoints.ListArp(ctx)
	if err != nil {
		return nil, err
	}
	eps, err := uc.endpoints.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	devs, err := uc.devices.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	devName := map[uint]string{}
	for _, d := range devs {
		devName[d.ID] = d.Name
	}
	epByMAC := map[string]*Endpoint{}
	for _, e := range eps {
		epByMAC[e.MAC] = e
	}

	var managed *ManagedSubnet
	resByIP := map[string]*IPReservation{}
	bindByIP := map[string]*IPBinding{}
	if uc.repo != nil {
		managed, _ = uc.repo.GetSubnetByCIDR(ctx, normCIDR)
		if rlist, err := uc.repo.ListReservations(ctx, ""); err == nil {
			for _, r := range rlist {
				if p := net.ParseIP(r.IP); p != nil && ipNet.Contains(p) {
					resByIP[r.IP] = r
				}
			}
		}
		if blist, err := uc.ListBindings(ctx, "", "", ""); err == nil {
			for _, b := range blist {
				if p := net.ParseIP(b.IP); p != nil && ipNet.Contains(p) {
					bindByIP[b.IP] = b
				}
			}
		}
	}

	ifs, _ := uc.devices.ListAllInterfaces(ctx)
	ipMACs, _ := collectIPMACs(devs, arps, ipNet)
	macToDev := buildDeviceMACIndex(devs, ifs, arps)

	uc.scanMu.RLock()
	aliveSet := uc.scanAlive[normCIDR]
	uc.scanMu.RUnlock()

	totalHosts := cidrHostCount(ipNet)
	renderCount := totalHosts
	if renderCount > 1024 {
		renderCount = 1024
	}
	base := binary.BigEndian.Uint32(ipNet.IP.To4())

	leases := make([]IPLease, 0, renderCount)
	var histBatch []*IPHistoryEntry
	used, conflicts := 0, 0
	for i := 1; i <= renderCount; i++ {
		b := make(net.IP, 4)
		binary.BigEndian.PutUint32(b, base+uint32(i))
		ipStr := b.String()
		mset := ipMACs[ipStr]
		lease := IPLease{
			IP:        ipStr,
			PingAlive: aliveSet[ipStr],
		}
		if res := resByIP[ipStr]; res != nil {
			lease.Reserved = true
			lease.ReservationKind = res.Kind
			lease.ReservationNote = firstNonEmpty(res.Hostname, firstNonEmpty(res.Remark, res.Owner))
		}
		if bd := bindByIP[ipStr]; bd != nil && bd.Status != "offline" {
			lease.Compliance = bd.Status
		}
		if len(mset) == 0 {
			leases = append(leases, lease)
			continue
		}
		used++
		macs := make([]string, 0, len(mset))
		for m := range mset {
			macs = append(macs, m)
		}
		sort.Strings(macs)
		conflict := isIPConflict(mset, macToDev)
		if conflict {
			conflicts++
		}
		primary := macs[0]
		lease.Used = true
		lease.MAC = primary
		lease.MACs = macs
		lease.Conflict = conflict
		lease.Vendor = oui.Lookup(primary)
		if ep := epByMAC[primary]; ep != nil {
			lease.EndpointName = ep.Name
			lease.DeviceName = devName[ep.DeviceID]
			lease.IfName = ep.IfName
			histBatch = append(histBatch, &IPHistoryEntry{
				IP: ipStr, MAC: primary, EndpointName: ep.Name,
				DeviceID: ep.DeviceID, DeviceName: devName[ep.DeviceID], IfName: ep.IfName,
			})
		} else {
			histBatch = append(histBatch, &IPHistoryEntry{IP: ipStr, MAC: primary})
		}
		leases = append(leases, lease)
	}
	if uc.repo != nil && len(histBatch) > 0 {
		_ = uc.repo.RecordHistory(ctx, histBatch)
	}

	pct := 0.0
	if totalHosts > 0 {
		pct = math.Round(float64(used)*1000/float64(totalHosts)) / 10
	}
	sum := SubnetSummary{
		CIDR:          normCIDR,
		TotalHosts:    totalHosts,
		UsedHosts:     used,
		FreeHosts:     maxInt(0, totalHosts-used),
		ReservedHosts: len(resByIP),
		UsagePct:      pct,
		ConflictCount: conflicts,
	}
	if managed != nil {
		sum.ID = managed.ID
		sum.Name = managed.Name
		sum.VLAN = managed.VLAN
		sum.Site = managed.Site
		sum.Gateway = managed.Gateway
		sum.DhcpStart = managed.DhcpStart
		sum.DhcpEnd = managed.DhcpEnd
		sum.Description = managed.Description
		sum.Managed = true
	}
	return &SubnetDetail{Summary: sum, Leases: leases}, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (uc *IpamUsecase) SaveSubnet(ctx context.Context, s *ManagedSubnet) (*SubnetSummary, error) {
	if uc.repo == nil || s == nil {
		return nil, ErrSubnetInvalid
	}
	ip, ipNet, err := net.ParseCIDR(strings.TrimSpace(s.CIDR))
	if err != nil || ip.To4() == nil {
		return nil, ErrSubnetInvalid
	}
	s.CIDR = ipNet.String()
	s.Name = strings.TrimSpace(s.Name)
	s.Site = strings.TrimSpace(s.Site)
	s.Gateway = strings.TrimSpace(s.Gateway)
	s.DhcpStart = strings.TrimSpace(s.DhcpStart)
	s.DhcpEnd = strings.TrimSpace(s.DhcpEnd)
	s.Description = strings.TrimSpace(s.Description)
	saved, err := uc.repo.SaveSubnet(ctx, s)
	if err != nil {
		return nil, err
	}
	detail, err := uc.GetSubnetDetail(ctx, saved.CIDR)
	if err != nil {
		return &SubnetSummary{
			ID: saved.ID, CIDR: saved.CIDR, Name: saved.Name, VLAN: saved.VLAN,
			Site: saved.Site, Gateway: saved.Gateway, DhcpStart: saved.DhcpStart,
			DhcpEnd: saved.DhcpEnd, Description: saved.Description, Managed: true,
			TotalHosts: cidrHostCount(ipNet),
		}, nil
	}
	return &detail.Summary, nil
}

func (uc *IpamUsecase) DeleteSubnet(ctx context.Context, id uint) error {
	if uc.repo == nil || id == 0 {
		return ErrSubnetInvalid
	}
	return uc.repo.DeleteSubnet(ctx, id)
}

func (uc *IpamUsecase) ListReservations(ctx context.Context, cidr string) ([]*IPReservation, error) {
	if uc.repo == nil {
		return nil, nil
	}
	return uc.repo.ListReservations(ctx, strings.TrimSpace(cidr))
}

func (uc *IpamUsecase) SaveReservation(ctx context.Context, r *IPReservation) (*IPReservation, error) {
	if uc.repo == nil || r == nil || !ValidEndpointIP(strings.TrimSpace(r.IP)) {
		return nil, ErrSubnetInvalid
	}
	r.IP = strings.TrimSpace(r.IP)
	r.CIDR = strings.TrimSpace(r.CIDR)
	if r.CIDR == "" {
		r.CIDR = ipv4To24(r.IP)
	}
	r.Kind = strings.TrimSpace(r.Kind)
	if r.Kind == "" {
		r.Kind = "static"
	}
	r.MAC = NormalizeMAC(r.MAC)
	return uc.repo.SaveReservation(ctx, r)
}

func (uc *IpamUsecase) DeleteReservation(ctx context.Context, id uint) error {
	if uc.repo == nil || id == 0 {
		return ErrSubnetInvalid
	}
	return uc.repo.DeleteReservation(ctx, id)
}

// ListBindings 返回 IP-MAC-Port 基线绑定列表，并实时比对当前 ARP/终端状态计算合规性。
func (uc *IpamUsecase) ListBindings(ctx context.Context, site, statusFilter, keyword string) ([]*IPBinding, error) {
	if uc.repo == nil {
		return nil, nil
	}
	list, err := uc.repo.ListBindings(ctx, strings.TrimSpace(site), keyword)
	if err != nil {
		return nil, err
	}
	devs, _ := uc.devices.ListAll(ctx)
	devName := map[uint]string{}
	for _, d := range devs {
		devName[d.ID] = d.Name
	}
	arps, _ := uc.endpoints.ListArp(ctx)
	eps, _ := uc.endpoints.ListAll(ctx)

	ifs, _ := uc.devices.ListAllInterfaces(ctx)
	macToDev := buildDeviceMACIndex(devs, ifs, arps)

	ipToMACs := map[string]map[string]bool{}
	for _, a := range arps {
		if m := NormalizeMAC(a.MAC); ValidEndpointMAC(m) && !isVirtualRouterMAC(m) {
			if ipToMACs[a.IP] == nil {
				ipToMACs[a.IP] = map[string]bool{}
			}
			ipToMACs[a.IP][m] = true
		}
	}
	epByMAC := map[string]*Endpoint{}
	for _, e := range eps {
		epByMAC[e.MAC] = e
	}

	out := make([]*IPBinding, 0, len(list))
	for _, b := range list {
		if b.Site != "" && !SiteAllowed(ctx, b.Site) {
			continue
		}
		if b.DeviceID > 0 {
			b.DeviceName = devName[b.DeviceID]
		}
		normMAC := NormalizeMAC(b.MAC)
		mset := ipToMACs[b.IP]
		ep := epByMAC[normMAC]

		switch {
		case len(mset) == 0 && (ep == nil || ep.Status != EndpointOnline):
			b.Status = "offline"
		case len(mset) > 0 && !mset[normMAC]:
			macs := make([]string, 0, len(mset))
			for m := range mset {
				macs = append(macs, m)
			}
			sort.Strings(macs)
			b.Status = "violated"
			b.ViolationDetail = fmt.Sprintf("IP %s 当前被非绑定 MAC 使用: %s (基线 %s)", b.IP, strings.Join(macs, ","), normMAC)
		case isIPConflict(mset, macToDev):
			b.Status = "violated"
			b.ViolationDetail = fmt.Sprintf("IP %s 存在多 MAC 冲突", b.IP)
		case b.DeviceID > 0 && ep != nil && ep.DeviceID > 0 && (ep.DeviceID != b.DeviceID || (b.IfIndex > 0 && ep.IfIndex != b.IfIndex)):
			b.Status = "violated"
			b.ViolationDetail = fmt.Sprintf("终端 %s 接入位置偏离基线: 当前 %s %s (基线 %s %s)",
				normMAC, devName[ep.DeviceID], ep.IfName, devName[b.DeviceID], b.IfName)
		default:
			b.Status = "compliant"
		}
		if statusFilter != "" && b.Status != statusFilter {
			continue
		}
		out = append(out, b)
	}
	return out, nil
}

func (uc *IpamUsecase) SaveBinding(ctx context.Context, b *IPBinding) (*IPBinding, error) {
	if uc.repo == nil || b == nil {
		return nil, ErrSubnetInvalid
	}
	b.IP = strings.TrimSpace(b.IP)
	b.MAC = NormalizeMAC(b.MAC)
	if !ValidEndpointIP(b.IP) || !ValidEndpointMAC(b.MAC) {
		return nil, ErrSubnetInvalid
	}
	return uc.repo.SaveBinding(ctx, b)
}

func (uc *IpamUsecase) DeleteBinding(ctx context.Context, id uint) error {
	if uc.repo == nil || id == 0 {
		return ErrSubnetInvalid
	}
	return uc.repo.DeleteBinding(ctx, id)
}

// GetIpHistory 查询单个 IP 的历史 MAC/终端使用轨迹。
func (uc *IpamUsecase) GetIpHistory(ctx context.Context, ip string) ([]*IPHistoryEntry, error) {
	ip = strings.TrimSpace(ip)
	if !ValidEndpointIP(ip) {
		return nil, ErrSubnetInvalid
	}
	var persisted []*IPHistoryEntry
	if uc.repo != nil {
		persisted, _ = uc.repo.ListHistory(ctx, ip)
	}
	seen := map[string]bool{}
	for _, h := range persisted {
		seen[h.MAC] = true
	}
	// 合并当前在线终端/ARP 实时记录，保证首次查询即有轨迹
	eps, _ := uc.endpoints.ListAll(ctx)
	devs, _ := uc.devices.ListAll(ctx)
	devName := map[uint]string{}
	for _, d := range devs {
		devName[d.ID] = d.Name
	}
	var toRecord []*IPHistoryEntry
	for _, e := range eps {
		match := e.IP == ip
		if !match {
			for _, x := range e.IPs {
				if x == ip {
					match = true
					break
				}
			}
		}
		if match && !seen[e.MAC] {
			seen[e.MAC] = true
			entry := &IPHistoryEntry{
				IP: ip, MAC: e.MAC, EndpointName: e.Name,
				DeviceID: e.DeviceID, DeviceName: devName[e.DeviceID], IfName: e.IfName,
				FirstSeen: e.FirstSeen, LastSeen: e.LastSeen,
			}
			persisted = append(persisted, entry)
			toRecord = append(toRecord, entry)
		}
	}
	if uc.repo != nil && len(toRecord) > 0 {
		_ = uc.repo.RecordHistory(ctx, toRecord)
	}
	sort.Slice(persisted, func(i, j int) bool { return persisted[i].LastSeen.After(persisted[j].LastSeen) })
	return persisted, nil
}

// ScanSubnet 主动对子网执行 ICMP Ping 在线探测补盲(模拟模式返回确定性结果)。
func (uc *IpamUsecase) ScanSubnet(ctx context.Context, cidr string) (*SubnetScanResult, error) {
	ip, ipNet, err := net.ParseCIDR(strings.TrimSpace(cidr))
	if err != nil || ip.To4() == nil {
		return nil, ErrSubnetInvalid
	}
	normCIDR := ipNet.String()
	hostCount := cidrHostCount(ipNet)
	if hostCount > 254 {
		hostCount = 254
	}
	base := binary.BigEndian.Uint32(ipNet.IP.To4())

	// 已知 ARP IP 集合
	knownIPs := map[string]bool{}
	if arps, err := uc.endpoints.ListArp(ctx); err == nil {
		for _, a := range arps {
			knownIPs[a.IP] = true
		}
	}
	if devs, err := uc.devices.ListAll(ctx); err == nil {
		for _, d := range devs {
			knownIPs[d.MgmtIP] = true
			for _, dip := range d.IPs {
				knownIPs[dip] = true
			}
		}
	}

	aliveSet := map[string]bool{}
	var aliveIPs, newlySeen []string
	now := time.Now()

	if uc.opts.Simulate {
		// 模拟模式: 已知 IP 全部存活 + 确定性补盲 2 个未在 ARP 中的主机(.250 / .251)
		for i := 1; i <= hostCount; i++ {
			b := make(net.IP, 4)
			binary.BigEndian.PutUint32(b, base+uint32(i))
			s := b.String()
			if knownIPs[s] || i == hostCount-3 || i == hostCount-2 {
				aliveSet[s] = true
				aliveIPs = append(aliveIPs, s)
				if !knownIPs[s] {
					newlySeen = append(newlySeen, s)
				}
			}
		}
	} else {
		// 真实网络: 并发 32 协程执行快速 Ping 探测
		jobs := make(chan string, hostCount)
		for i := 1; i <= hostCount; i++ {
			b := make(net.IP, 4)
			binary.BigEndian.PutUint32(b, base+uint32(i))
			jobs <- b.String()
		}
		close(jobs)

		var mu sync.Mutex
		var wg sync.WaitGroup
		workers := 32
		if hostCount < workers {
			workers = hostCount
		}
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for target := range jobs {
					if probeHostAlive(ctx, target) {
						mu.Lock()
						aliveSet[target] = true
						aliveIPs = append(aliveIPs, target)
						if !knownIPs[target] {
							newlySeen = append(newlySeen, target)
						}
						mu.Unlock()
					}
				}
			}()
		}
		wg.Wait()
		sort.Strings(aliveIPs)
		sort.Strings(newlySeen)
	}

	uc.scanMu.Lock()
	uc.scanAlive[normCIDR] = aliveSet
	uc.scanMu.Unlock()

	return &SubnetScanResult{
		CIDR:         normCIDR,
		Probed:       hostCount,
		Alive:        len(aliveIPs),
		AliveIPs:     aliveIPs,
		NewlySeenIPs: newlySeen,
		ScannedAt:    now,
	}, nil
}

func probeHostAlive(ctx context.Context, ip string) bool {
	pctx, cancel := context.WithTimeout(ctx, 600*time.Millisecond)
	defer cancel()
	args := []string{"-c", "1", "-W", "1", ip}
	if runtime.GOOS == "darwin" {
		args = []string{"-c", "1", "-W", "500", ip}
	}
	if err := exec.CommandContext(pctx, "ping", args...).Run(); err == nil {
		return true
	}
	// 无 ICMP 权限时回退快速 TCP 探测常用端口
	d := net.Dialer{Timeout: 300 * time.Millisecond}
	for _, port := range []string{"80", "443", "22"} {
		if conn, err := d.DialContext(pctx, "tcp", net.JoinHostPort(ip, port)); err == nil {
			_ = conn.Close()
			return true
		}
	}
	return false
}

// ListAnomalies 聚合检测四类网络异常: IP 冲突 / 疑似私接小交换机 / MAC 多口漂移 / 基线绑定违例。
func (uc *IpamUsecase) ListAnomalies(ctx context.Context) ([]NetworkAnomaly, error) {
	devs, err := uc.devices.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	ifs, err := uc.devices.ListAllInterfaces(ctx)
	if err != nil {
		return nil, err
	}
	arps, err := uc.endpoints.ListArp(ctx)
	if err != nil {
		return nil, err
	}
	fdb, err := uc.endpoints.ListFdb(ctx)
	if err != nil {
		return nil, err
	}

	devName := map[uint]string{}
	for _, d := range devs {
		devName[d.ID] = d.Name
	}
	ifByKey := map[IfKey]*Interface{}
	var out []NetworkAnomaly

	// 1. 疑似私接小交换机/HUB
	for _, it := range ifs {
		ifByKey[IfKey{it.DeviceID, it.IfIndex}] = it
		if it.Kind == IfKindSuspect {
			out = append(out, NetworkAnomaly{
				Kind:       "suspect_hub",
				Severity:   SeverityWarning,
				Target:     fmt.Sprintf("%s %s", devName[it.DeviceID], it.Name),
				Detail:     fmt.Sprintf("无 LLDP 邻居但学习到 %d 个 MAC，疑似私接小交换机/HUB", it.MACCount),
				DeviceID:   it.DeviceID,
				DeviceName: devName[it.DeviceID],
				IfName:     it.Name,
			})
		}
	}

	// 2. IP 冲突(同一 IP 对应多个不同 MAC，排除虚拟网关 MAC 与同设备多接口/Vlanif MAC)
	macToDev := buildDeviceMACIndex(devs, ifs, arps)
	ipMACs := map[string]map[string]bool{}
	for _, a := range arps {
		if !ValidEndpointIP(a.IP) {
			continue
		}
		m := NormalizeMAC(a.MAC)
		if !ValidEndpointMAC(m) || isVirtualRouterMAC(m) {
			continue
		}
		if ipMACs[a.IP] == nil {
			ipMACs[a.IP] = map[string]bool{}
		}
		ipMACs[a.IP][m] = true
	}
	for ip, mset := range ipMACs {
		if isIPConflict(mset, macToDev) {
			macs := make([]string, 0, len(mset))
			for m := range mset {
				macs = append(macs, m)
			}
			sort.Strings(macs)
			out = append(out, NetworkAnomaly{
				Kind:     "ip_conflict",
				Severity: SeverityCritical,
				Target:   ip,
				Detail:   fmt.Sprintf("检测到 %d 个不同 MAC 争用同一 IP: %s", len(macs), strings.Join(macs, ", ")),
			})
		}
	}

	// 3. MAC 同时出现在多个边缘口(疑似二层环路或频繁漂移)
	macEdgePorts := map[string]map[string]bool{}
	for _, f := range fdb {
		it := ifByKey[IfKey{f.DeviceID, f.IfIndex}]
		if it == nil || (it.Kind != IfKindEdge && it.Kind != IfKindSuspect) {
			continue
		}
		m := NormalizeMAC(f.MAC)
		if !ValidEndpointMAC(m) {
			continue
		}
		if macEdgePorts[m] == nil {
			macEdgePorts[m] = map[string]bool{}
		}
		macEdgePorts[m][fmt.Sprintf("%s:%s", devName[f.DeviceID], it.Name)] = true
	}
	for m, ports := range macEdgePorts {
		if len(ports) > 1 {
			ps := make([]string, 0, len(ports))
			for p := range ports {
				ps = append(ps, p)
			}
			sort.Strings(ps)
			out = append(out, NetworkAnomaly{
				Kind:     "mac_flap",
				Severity: SeverityWarning,
				Target:   m,
				Detail:   "同一 MAC 同时出现在多个边缘端口: " + strings.Join(ps, ", "),
			})
		}
	}

	// 4. IP-MAC-Port 基线绑定违例
	if bindings, err := uc.ListBindings(ctx, "", "violated", ""); err == nil {
		for _, b := range bindings {
			out = append(out, NetworkAnomaly{
				Kind:       "binding_violation",
				Severity:   SeverityCritical,
				Target:     b.IP,
				Detail:     firstNonEmpty(b.ViolationDetail, fmt.Sprintf("IP-MAC-Port 合规绑定违例 (%s / %s)", b.IP, b.MAC)),
				DeviceID:   b.DeviceID,
				DeviceName: b.DeviceName,
				IfName:     b.IfName,
			})
		}
	}

	return out, nil
}

func ipv4To24(ipStr string) string {
	p := net.ParseIP(strings.TrimSpace(ipStr)).To4()
	if p == nil || !ValidEndpointIP(ipStr) {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d.0/24", p[0], p[1], p[2])
}
