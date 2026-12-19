package snmpx

import (
	"context"
	"strings"
	"sync"

	"hoptrace/internal/biz"
)

// DriverCapabilities 厂商驱动能力声明,用于避免向不支持的设备发起冗余 SNMP Walk。
type DriverCapabilities struct {
	WirelessAC bool // 支持无线 AC STA/AP MIB
	CDP        bool // 支持 Cisco CDP 邻居发现兜底
	PerVLANFDB bool // 支持按 VLAN Context 读取 BRIDGE-MIB MAC 表
	OpticalDOM bool // 支持厂商私有光模块 DOM 指标补充
	PoEPower   bool // 支持厂商单口 PoE 毫瓦级功率读取
	HASync     bool // 支持防火墙双机热备(如华为 HRP)状态读取
}

// PortOpticalDOM 单端口光模块数字诊断(DOM/DDM)指标。
type PortOpticalDOM struct {
	PortName string // 可选: 当光模块表以 entPhysicalIndex 索引时，填入 entPhysicalName 以按接口名精确匹配
	RxDbm    float64
	TxDbm    float64
	TempC    float64
	BiasMa   float64
	Serial   string
	Model    string
}

// VendorDriver 厂商私有 SNMP 采集扩展接口。
// 所有方法均为尽力而为: 未读到数据时返回零值, 由主流程或 GenericDriver 自动兜底。
type VendorDriver interface {
	Name() string
	Match(sys biz.SysInfo) bool
	Capabilities() DriverCapabilities

	ReadHealth(ctx context.Context, sess Session) (cpu, mem, temp int)
	ReadEntityExtra(ctx context.Context, sess Session) EntityExtra
	ReadLAGMembers(ctx context.Context, sess Session) map[int]int
	ReadPrivateFDB(ctx context.Context, sess Session) []biz.FdbEntry
	ReadPerVLANFDB(ctx context.Context, sess Session, dialer Dialer, t biz.Target) []biz.FdbEntry
	ReadExtraNeighbors(ctx context.Context, sess Session, ifs []*biz.Interface) []*biz.Neighbor
	ReadWirelessSTAs(ctx context.Context, sess Session) []biz.WirelessSTA
	ReadWirelessAPs(ctx context.Context, sess Session) []biz.WirelessAP
	ReadOpticalDOM(ctx context.Context, sess Session) map[int]PortOpticalDOM
	ReadPortPoEWatts(ctx context.Context, sess Session) map[int]float64
	ReadHAState(ctx context.Context, sess Session) (role, group string)
	NormalizeInterface(it *biz.Interface)
}

// baseDriver 为各厂商驱动提供默认空实现, 便于按需覆写。
type baseDriver struct{}

func (baseDriver) Capabilities() DriverCapabilities                                          { return DriverCapabilities{} }
func (baseDriver) ReadHealth(context.Context, Session) (int, int, int)                       { return -1, -1, -1 }
func (baseDriver) ReadEntityExtra(context.Context, Session) EntityExtra                      { return EntityExtra{} }
func (baseDriver) ReadLAGMembers(context.Context, Session) map[int]int                       { return nil }
func (baseDriver) ReadPrivateFDB(context.Context, Session) []biz.FdbEntry                    { return nil }
func (baseDriver) ReadPerVLANFDB(context.Context, Session, Dialer, biz.Target) []biz.FdbEntry { return nil }
func (baseDriver) ReadExtraNeighbors(context.Context, Session, []*biz.Interface) []*biz.Neighbor {
	return nil
}
func (baseDriver) ReadWirelessSTAs(context.Context, Session) []biz.WirelessSTA { return nil }
func (baseDriver) ReadWirelessAPs(context.Context, Session) []biz.WirelessAP   { return nil }
func (baseDriver) ReadOpticalDOM(context.Context, Session) map[int]PortOpticalDOM {
	return nil
}
func (baseDriver) ReadPortPoEWatts(context.Context, Session) map[int]float64 { return nil }
func (baseDriver) ReadHAState(context.Context, Session) (string, string)     { return "", "" }
func (baseDriver) NormalizeInterface(*biz.Interface)                         {}

// DriverRegistry 可动态注册扩展的多厂商驱动注册表。
type DriverRegistry struct {
	mu      sync.RWMutex
	drivers []VendorDriver
}

var globalRegistry = &DriverRegistry{
	drivers: []VendorDriver{
		huaweiDriver{},
		ruijieDriver{},
		h3cDriver{},
		ciscoDriver{},
		juniperDriver{},
		fortinetDriver{},
		mikrotikDriver{},
		aristaDriver{},
		zteDriver{},
	},
}

// RegisterDriver 注册自定义厂商/型号采集驱动(优先于内置驱动匹配)。
func RegisterDriver(d VendorDriver) {
	if d == nil {
		return
	}
	globalRegistry.mu.Lock()
	globalRegistry.drivers = append([]VendorDriver{d}, globalRegistry.drivers...)
	globalRegistry.mu.Unlock()
}

func matchDriver(sys biz.SysInfo) VendorDriver {
	globalRegistry.mu.RLock()
	defer globalRegistry.mu.RUnlock()
	for _, d := range globalRegistry.drivers {
		if d.Match(sys) {
			return d
		}
	}
	return nil
}

// ---------- 公共 SNMP 读取辅助 ----------

// EntityExtra 厂商私有 MIB 对实体信息(序列号/型号/版本/堆叠)的补充。
type EntityExtra struct {
	Serial       string
	Model        string
	OSVersion    string
	StackMembers int
}

func walkMaxInt(ctx context.Context, sess Session, oid string, lo, hi int) int {
	pdus, err := sess.Walk(ctx, oid)
	if err != nil {
		return -1
	}
	best := -1
	for _, p := range pdus {
		v := int(pduInt64(p))
		if v >= lo && v <= hi && v > best {
			best = v
		}
	}
	return best
}

func walkAvgInt(ctx context.Context, sess Session, oid string, lo, hi int) int {
	pdus, err := sess.Walk(ctx, oid)
	if err != nil || len(pdus) == 0 {
		return 0
	}
	sum, cnt := 0, 0
	for _, p := range pdus {
		v := int(pduInt64(p))
		if v >= lo && v <= hi {
			sum += v
			cnt++
		}
	}
	if cnt == 0 {
		return 0
	}
	return sum / cnt
}

func getScalarInt(ctx context.Context, sess Session, oid string, lo, hi int) int {
	pdus, err := sess.Get(ctx, []string{oid})
	if err != nil || len(pdus) == 0 {
		return -1
	}
	v := int(pduInt64(pdus[0]))
	if v < lo || v > hi {
		return -1
	}
	return v
}

func getScalarString(ctx context.Context, sess Session, oid string) string {
	pdus, err := sess.Get(ctx, []string{oid})
	if err != nil || len(pdus) == 0 {
		return ""
	}
	return pduString(pdus[0])
}

func walkFirstString(ctx context.Context, sess Session, oid string) string {
	pdus, err := sess.Walk(ctx, oid)
	if err != nil {
		return ""
	}
	for _, p := range pdus {
		if s := pduString(p); s != "" {
			return s
		}
	}
	return ""
}

func hasEnterprisePrefix(sysOID, entID string) bool {
	oid := strings.TrimPrefix(sysOID, ".")
	prefix := "1.3.6.1.4.1." + entID
	return oid == prefix || strings.HasPrefix(oid, prefix+".")
}

func isLagPrefixWithDigit(lowerName, prefix string) bool {
	if !strings.HasPrefix(lowerName, prefix) {
		return false
	}
	rest := strings.TrimSpace(lowerName[len(prefix):])
	return len(rest) > 0 && rest[0] >= '0' && rest[0] <= '9'
}
