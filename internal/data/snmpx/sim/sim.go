package sim

import (
	"context"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"hoptrace/internal/biz"
	"hoptrace/internal/data/snmpx"

	"github.com/gosnmp/gosnmp"
)

// Dialer 内置华为风格模拟网络(网段 10.255.0.0/24),供无真机时联调与端到端回归测试。
// 网络结构:
//   - 10.255.0.1  FW-Edge-01     Huawei USG6510E 防火墙(网关/ARP 源,无 FDB)
//   - 10.255.0.2  SW-Core-01     Huawei CE6850-48S6Q-EI 核心交换机(iStack 2台堆叠,含 ARP)
//   - 10.255.0.3  SW-Agg-F1      Huawei S5735-S24T4X 汇聚交换机(与 Core 有 2 条成员口组成 Eth-Trunk1)
//   - 10.255.0.11 SW-Acc-F1-A    Huawei S5720-28P-LI-AC 接入交换机(PC / IP电话 / 打印机)
//   - 10.255.0.12 SW-Acc-F1-B    Huawei S5720-28P-LI-AC 接入交换机(AP / 海康摄像头 / 服务器 / 手机 + 1台未纳管邻居交换机)
type Dialer struct {
	devices map[string]map[string]snmpx.PDU
}

func NewDialer() *Dialer {
	devs := buildDemoNetwork()
	for ip, mib := range buildEnterpriseNetwork() {
		devs[ip] = mib
	}
	return &Dialer{devices: devs}
}

func (d *Dialer) Dial(_ context.Context, t biz.Target) (snmpx.Session, error) {
	if t.Credential == nil {
		return nil, fmt.Errorf("sim: missing credential")
	}
	// 允许任意非空 v2c community 或 v3 username 通过演示
	if t.Credential.Version == "v2c" && t.Credential.Community == "" {
		return nil, fmt.Errorf("sim: empty community")
	}
	mib, ok := d.devices[t.IP]
	if !ok {
		return nil, fmt.Errorf("sim: host %s unreachable", t.IP)
	}
	return &simSession{mib: mib}, nil
}

type simSession struct {
	mib map[string]snmpx.PDU
}

func (s *simSession) Get(_ context.Context, oids []string) ([]snmpx.PDU, error) {
	var out []snmpx.PDU
	for _, oid := range oids {
		k := strings.TrimPrefix(oid, ".")
		if p, ok := s.mib[k]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

func (s *simSession) Walk(_ context.Context, rootOID string) ([]snmpx.PDU, error) {
	prefix := strings.TrimPrefix(rootOID, ".") + "."
	var keys []string
	for k := range s.mib {
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	out := make([]snmpx.PDU, 0, len(keys))
	for _, k := range keys {
		out = append(out, s.mib[k])
	}
	return out, nil
}

func (s *simSession) Close() error { return nil }

// ---------- 模拟 MIB 生成 ----------

type simPort struct {
	idx       int
	name      string
	ifType    int
	speed     int64 // Mbps
	mac       string
	aggIdx    int
	alias     string
	operDown  bool
	inOctets  uint64
	outOctets uint64
}

type simLLDP struct {
	locIdx    int
	remChass  string
	remPort   string
	remSys    string
	remDesc   string
	remMgmtIP string
	remCaps   byte
}

type simFDB struct {
	vlan  int
	mac   string
	ifIdx int
}

type simARP struct {
	ifIdx int
	ip    string
	mac   string
}

type simDev struct {
	ip     string
	name   string
	descr  string
	oid    string
	loc    string
	serial string
	stack  int
	cpu    int
	mem    int
	temp   int
	chass  string
	ports  []simPort
	lldp   []simLLDP
	fdb    []simFDB
	arp    []simARP
}

func buildDemoNetwork() map[string]map[string]snmpx.PDU {
	// 终端 MAC(使用真实 OUI 以便识别厂商与类型)
	const (
		macPC1    = "f8:bc:12:11:22:01" // Dell
		macPC2    = "3c:97:0e:11:22:02" // Lenovo / Wistron
		macPhone  = "00:15:65:11:22:03" // Yealink
		macPrint  = "00:1e:8f:11:22:04" // Canon
		macAP     = "78:8a:20:11:22:05" // Ubiquiti
		macCam    = "c0:56:e3:11:22:06" // Hikvision
		macServer = "0c:c4:7a:11:22:07" // Supermicro
		macMobile = "f0:18:98:11:22:08" // Apple
	)

	arps := []simARP{
		{1, "10.255.10.101", macPC1},
		{1, "10.255.10.102", macPC2},
		{1, "10.255.20.201", macPhone},
		{1, "10.255.10.150", macPrint},
		{1, "10.255.30.10", macAP},
		{1, "10.255.40.21", macCam},
		{1, "10.255.50.10", macServer},
		{1, "10.255.10.188", macMobile},
	}

	devs := []simDev{
		{
			ip: "10.255.0.1", name: "FW-Edge-01", loc: "核心机房-A01",
			oid:    "1.3.6.1.4.1.2011.2.82.1",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (USG6510E V600R007C20SPC300)",
			serial: "2102352UAB10N1000001", stack: 1, cpu: 18, mem: 42, temp: 39,
			chass: "48:0f:cf:00:01:00",
			ports: []simPort{
				{idx: 1, name: "GigabitEthernet1/0/1", ifType: 6, speed: 1000, mac: "48:0f:cf:00:01:01"},
				{idx: 2, name: "GigabitEthernet1/0/2", ifType: 6, speed: 1000, mac: "48:0f:cf:00:01:02"},
			},
			lldp: []simLLDP{
				{1, "48:0f:cf:00:02:00", "XGigabitEthernet0/0/1", "SW-Core-01", "Huawei CE6850", "10.255.0.2", 0x28},
			},
			arp: arps,
		},
		{
			ip: "10.255.0.2", name: "SW-Core-01", loc: "核心机房-A02",
			oid:    "1.3.6.1.4.1.2011.2.239.5",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 8.180 (CE6850-48S6Q-EI V200R005C10SPC800)",
			serial: "2102351CE610N2000002", stack: 2, cpu: 24, mem: 51, temp: 41,
			chass: "48:0f:cf:00:02:00",
			ports: []simPort{
				{idx: 1, name: "XGigabitEthernet0/0/1", ifType: 6, speed: 10000, mac: "48:0f:cf:00:02:01"},
				{idx: 2, name: "XGigabitEthernet0/0/2", ifType: 6, speed: 10000, mac: "48:0f:cf:00:02:02", aggIdx: 100},
				{idx: 3, name: "XGigabitEthernet0/0/3", ifType: 6, speed: 10000, mac: "48:0f:cf:00:02:03", aggIdx: 100},
				{idx: 100, name: "Eth-Trunk1", ifType: 161, speed: 20000, mac: "48:0f:cf:00:02:10"},
			},
			lldp: []simLLDP{
				{1, "48:0f:cf:00:01:00", "GigabitEthernet1/0/1", "FW-Edge-01", "Huawei USG6510E", "10.255.0.1", 0x08},
				{2, "48:0f:cf:00:03:00", "XGigabitEthernet0/0/1", "SW-Agg-F1", "Huawei S5735", "10.255.0.3", 0x20},
				{3, "48:0f:cf:00:03:00", "XGigabitEthernet0/0/2", "SW-Agg-F1", "Huawei S5735", "10.255.0.3", 0x20},
			},
			arp: arps,
		},
		{
			ip: "10.255.0.3", name: "SW-Agg-F1", loc: "1楼弱电间",
			oid:    "1.3.6.1.4.1.2011.2.23.600",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (S5735-S24T4X V200R021C00SPC100)",
			serial: "2102353S5710N3000003", stack: 1, cpu: 15, mem: 36, temp: 35,
			chass: "48:0f:cf:00:03:00",
			ports: []simPort{
				{idx: 1, name: "XGigabitEthernet0/0/1", ifType: 6, speed: 10000, mac: "48:0f:cf:00:03:01", aggIdx: 100},
				{idx: 2, name: "XGigabitEthernet0/0/2", ifType: 6, speed: 10000, mac: "48:0f:cf:00:03:02", aggIdx: 100},
				{idx: 3, name: "GigabitEthernet0/0/1", ifType: 6, speed: 1000, mac: "48:0f:cf:00:03:03"},
				{idx: 4, name: "GigabitEthernet0/0/2", ifType: 6, speed: 1000, mac: "48:0f:cf:00:03:04"},
				{idx: 100, name: "Eth-Trunk1", ifType: 161, speed: 20000, mac: "48:0f:cf:00:03:10"},
			},
			lldp: []simLLDP{
				{1, "48:0f:cf:00:02:00", "XGigabitEthernet0/0/2", "SW-Core-01", "Huawei CE6850", "10.255.0.2", 0x28},
				{2, "48:0f:cf:00:02:00", "XGigabitEthernet0/0/3", "SW-Core-01", "Huawei CE6850", "10.255.0.2", 0x28},
				{3, "48:0f:cf:00:11:00", "GigabitEthernet0/0/24", "SW-Acc-F1-A", "Huawei S5720", "10.255.0.11", 0x20},
				{4, "48:0f:cf:00:12:00", "GigabitEthernet0/0/24", "SW-Acc-F1-B", "Huawei S5720", "10.255.0.12", 0x20},
			},
			// 汇聚上联口也会学到下游 MAC,用来验证终端引擎是否正确过滤上联口
			fdb: []simFDB{
				{10, macPC1, 3}, {10, macPC2, 3}, {20, macPhone, 3}, {10, macPrint, 3},
				{30, macAP, 4}, {40, macCam, 4}, {50, macServer, 4}, {10, macMobile, 4},
			},
		},
		{
			ip: "10.255.0.11", name: "SW-Acc-F1-A", loc: "1楼办公区A",
			oid:    "1.3.6.1.4.1.2011.2.23.380",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (S5720-28P-LI-AC V200R011C10SPC600)",
			serial: "2102354S5710N4000011", stack: 1, cpu: 12, mem: 31, temp: 33,
			chass: "48:0f:cf:00:11:00",
			ports: []simPort{
				{idx: 1, name: "GigabitEthernet0/0/1", ifType: 6, speed: 1000, mac: "48:0f:cf:00:11:01"},
				{idx: 2, name: "GigabitEthernet0/0/2", ifType: 6, speed: 1000, mac: "48:0f:cf:00:11:02"},
				{idx: 3, name: "GigabitEthernet0/0/3", ifType: 6, speed: 1000, mac: "48:0f:cf:00:11:03"},
				{idx: 4, name: "GigabitEthernet0/0/4", ifType: 6, speed: 1000, mac: "48:0f:cf:00:11:04"},
				{idx: 24, name: "GigabitEthernet0/0/24", ifType: 6, speed: 1000, mac: "48:0f:cf:00:11:24"},
			},
			lldp: []simLLDP{
				{24, "48:0f:cf:00:03:00", "GigabitEthernet0/0/1", "SW-Agg-F1", "Huawei S5735", "10.255.0.3", 0x20},
				{3, macPhone, "Port1", "IPPhone-FrontDesk", "Yealink SIP-T46U", "10.255.20.201", 0x04},
			},
			fdb: []simFDB{
				{10, macPC1, 1},
				{10, macPC2, 2},
				{20, macPhone, 3},
				{10, macPrint, 4},
			},
		},
		{
			ip: "10.255.0.12", name: "SW-Acc-F1-B", loc: "1楼办公区B",
			oid:    "1.3.6.1.4.1.2011.2.23.380",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (S5720-28P-LI-AC V200R011C10SPC600)",
			serial: "2102354S5710N4000012", stack: 1, cpu: 14, mem: 33, temp: 34,
			chass: "48:0f:cf:00:12:00",
			ports: []simPort{
				{idx: 1, name: "GigabitEthernet0/0/1", ifType: 6, speed: 1000, mac: "48:0f:cf:00:12:01"},
				{idx: 2, name: "GigabitEthernet0/0/2", ifType: 6, speed: 1000, mac: "48:0f:cf:00:12:02"},
				{idx: 3, name: "GigabitEthernet0/0/3", ifType: 6, speed: 1000, mac: "48:0f:cf:00:12:03"},
				{idx: 4, name: "GigabitEthernet0/0/4", ifType: 6, speed: 1000, mac: "48:0f:cf:00:12:04"},
				{idx: 23, name: "GigabitEthernet0/0/23", ifType: 6, speed: 1000, mac: "48:0f:cf:00:12:23"},
				{idx: 24, name: "GigabitEthernet0/0/24", ifType: 6, speed: 1000, mac: "48:0f:cf:00:12:24"},
			},
			lldp: []simLLDP{
				{24, "48:0f:cf:00:03:00", "GigabitEthernet0/0/2", "SW-Agg-F1", "Huawei S5735", "10.255.0.3", 0x20},
				{1, macAP, "eth0", "AP-F1-Meeting", "UniFi AP-AC-Pro", "10.255.30.10", 0x10},
				// 1 台无法 SNMP 访问的未纳管邻居,用来演示占位设备
				{23, "aa:bb:cc:99:00:01", "GigabitEthernet0/0/1", "SW-Unmanaged-Lab", "Third-party Switch", "10.255.0.99", 0x20},
			},
			fdb: []simFDB{
				{30, macAP, 1},
				{40, macCam, 2},
				{50, macServer, 3},
				{10, macMobile, 4},
			},
		},
	}

	out := make(map[string]map[string]snmpx.PDU, len(devs))
	for _, d := range devs {
		out[d.ip] = encodeDevice(d)
	}
	return out
}

func encodeDevice(d simDev) map[string]snmpx.PDU {
	m := map[string]snmpx.PDU{}
	putStr := func(oid, v string) { m[oid] = snmpx.PDU{OID: oid, Type: gosnmp.OctetString, Value: []byte(v)} }
	putBytes := func(oid string, v []byte) { m[oid] = snmpx.PDU{OID: oid, Type: gosnmp.OctetString, Value: v} }
	putInt := func(oid string, v int64) { m[oid] = snmpx.PDU{OID: oid, Type: gosnmp.Integer, Value: v} }

	putStr("1.3.6.1.2.1.1.1.0", d.descr)
	m["1.3.6.1.2.1.1.2.0"] = snmpx.PDU{OID: "1.3.6.1.2.1.1.2.0", Type: gosnmp.ObjectIdentifier, Value: d.oid}
	putInt("1.3.6.1.2.1.1.3.0", 86400*100*12)
	putStr("1.3.6.1.2.1.1.5.0", d.name)
	putStr("1.3.6.1.2.1.1.6.0", d.loc)
	putStr("1.3.6.1.2.1.4.20.1.1."+d.ip, d.ip)
	putBytes("1.0.8802.1.1.2.1.3.2.0", mustMAC(d.chass))

	for i := 1; i <= d.stack; i++ {
		putInt("1.3.6.1.2.1.47.1.1.1.1.5."+strconv.Itoa(i), 3)
	}
	putStr("1.3.6.1.2.1.47.1.1.1.1.11.1", d.serial)
	putInt("1.3.6.1.4.1.2011.5.25.31.1.1.1.1.5.1", int64(d.cpu))
	putInt("1.3.6.1.4.1.2011.5.25.31.1.1.1.1.7.1", int64(d.mem))
	putInt("1.3.6.1.4.1.2011.5.25.31.1.1.1.1.11.1", int64(d.temp))
	// 通用 HOST-RESOURCES-MIB / ENTITY-SENSOR-MIB 兜底，支持多厂商(H3C/Cisco/Ruijie)采集
	putInt("1.3.6.1.2.1.25.3.3.1.2.1", int64(d.cpu))
	m["1.3.6.1.2.1.25.2.3.1.2.1"] = snmpx.PDU{OID: "1.3.6.1.2.1.25.2.3.1.2.1", Type: gosnmp.ObjectIdentifier, Value: "1.3.6.1.2.1.25.2.1.2"}
	putStr("1.3.6.1.2.1.25.2.3.1.3.1", "Physical memory")
	putInt("1.3.6.1.2.1.25.2.3.1.5.1", 100)
	putInt("1.3.6.1.2.1.25.2.3.1.6.1", int64(d.mem))
	putInt("1.3.6.1.2.1.99.1.1.1.1.1", 8) // celsius
	putInt("1.3.6.1.2.1.99.1.1.1.3.1", 0)
	putInt("1.3.6.1.2.1.99.1.1.1.4.1", int64(d.temp))

	for _, p := range d.ports {
		s := strconv.Itoa(p.idx)
		putStr("1.3.6.1.2.1.2.2.1.2."+s, p.name)
		putStr("1.3.6.1.2.1.31.1.1.1.1."+s, p.name)
		if p.alias != "" {
			putStr("1.3.6.1.2.1.31.1.1.1.18."+s, p.alias)
		}
		putInt("1.3.6.1.2.1.2.2.1.3."+s, int64(p.ifType))
		putInt("1.3.6.1.2.1.31.1.1.1.15."+s, p.speed)
		putBytes("1.3.6.1.2.1.2.2.1.6."+s, mustMAC(p.mac))
		putInt("1.3.6.1.2.1.2.2.1.7."+s, 1)
		oper := int64(1)
		if p.operDown {
			oper = 2
		}
		putInt("1.3.6.1.2.1.2.2.1.8."+s, oper)
		if p.inOctets > 0 {
			m["1.3.6.1.2.1.31.1.1.1.6."+s] = snmpx.PDU{OID: "1.3.6.1.2.1.31.1.1.1.6." + s, Type: gosnmp.Counter64, Value: p.inOctets}
		}
		if p.outOctets > 0 {
			m["1.3.6.1.2.1.31.1.1.1.10."+s] = snmpx.PDU{OID: "1.3.6.1.2.1.31.1.1.1.10." + s, Type: gosnmp.Counter64, Value: p.outOctets}
		}
		putInt("1.3.6.1.2.1.17.1.4.1.2."+s, int64(p.idx))
		putStr("1.0.8802.1.1.2.1.3.7.1.3."+s, p.name)
		if p.aggIdx > 0 {
			putInt("1.2.840.10006.300.43.1.2.1.1.13."+s, int64(p.aggIdx))
		}
	}

	for i, n := range d.lldp {
		idx := fmt.Sprintf("0.%d.%d", n.locIdx, i+1)
		putInt("1.0.8802.1.1.2.1.4.1.1.4."+idx, 4) // macAddress
		putBytes("1.0.8802.1.1.2.1.4.1.1.5."+idx, mustMAC(n.remChass))
		putInt("1.0.8802.1.1.2.1.4.1.1.6."+idx, 5) // interfaceName
		putStr("1.0.8802.1.1.2.1.4.1.1.7."+idx, n.remPort)
		putStr("1.0.8802.1.1.2.1.4.1.1.8."+idx, n.remPort)
		putStr("1.0.8802.1.1.2.1.4.1.1.9."+idx, n.remSys)
		putStr("1.0.8802.1.1.2.1.4.1.1.10."+idx, n.remDesc)
		putBytes("1.0.8802.1.1.2.1.4.1.1.12."+idx, []byte{n.remCaps, 0})
		if n.remMgmtIP != "" {
			putInt("1.0.8802.1.1.2.1.4.2.1.3."+idx+".1.4."+n.remMgmtIP, 2)
		}
	}

	for _, f := range d.fdb {
		dec := macToDecOID(f.mac)
		suf := fmt.Sprintf("%d.%s", f.vlan, dec)
		putInt("1.3.6.1.2.1.17.7.1.2.2.1.2."+suf, int64(f.ifIdx))
		putInt("1.3.6.1.2.1.17.7.1.2.2.1.3."+suf, 3) // learned
	}

	for _, a := range d.arp {
		suf := fmt.Sprintf("%d.1.4.%s", a.ifIdx, a.ip)
		putBytes("1.3.6.1.2.1.4.35.1.4."+suf, mustMAC(a.mac))
	}

	// ---------- M4 增强模拟指标: STP / PVID / PoE / 光模块 DOM / VRRP / L3 路由 / 无线 AP ----------
	portVLAN := map[int]int{}
	for _, f := range d.fdb {
		if portVLAN[f.ifIdx] == 0 && f.vlan > 0 {
			portVLAN[f.ifIdx] = f.vlan
		}
	}
	lowerDescr := strings.ToLower(d.descr + " " + d.name)
	isPoESwitch := strings.Contains(lowerDescr, "28p") || strings.Contains(lowerDescr, "48p") || strings.Contains(lowerDescr, "poe") || strings.Contains(lowerDescr, "acc")
	var poeTotalMw int64

	for _, p := range d.ports {
		s := strconv.Itoa(p.idx)
		vid := portVLAN[p.idx]
		if vid == 0 {
			vid = 1
		}
		putInt("1.3.6.1.2.1.17.7.1.4.5.1.1."+s, int64(vid)) // dot1qPvid
		if p.ifType == 6 && !p.operDown {
			putInt("1.3.6.1.2.1.17.2.15.1.3."+s, 5) // STP forwarding(5)
		}
		// 万兆及以上光口生成 SFP+/QSFP+ 光模块数字诊断(DOM)数据
		if p.ifType == 6 && p.speed >= 10000 && !p.operDown {
			rxCenti := int64(-340 - (p.idx%5)*45) // -3.40 ~ -5.20 dBm
			if strings.HasPrefix(d.ip, "10.255.30.") && p.idx == 1 {
				rxCenti = -2560 // 模拟上海分支一条光衰偏大的上联光纤(-25.60 dBm)
			}
			putInt("1.3.6.1.4.1.2011.5.25.31.1.1.3.1.8."+s, rxCenti)
			putInt("1.3.6.1.4.1.2011.5.25.31.1.1.3.1.9."+s, -185)
			putInt("1.3.6.1.4.1.2011.5.25.31.1.1.3.1.5."+s, int64(38+p.idx%6))
			putInt("1.3.6.1.4.1.2011.5.25.31.1.1.3.1.7."+s, 680) // 6.80 mA
			putStr("1.3.6.1.4.1.2011.5.25.31.1.1.3.1.4."+s, fmt.Sprintf("HW-OPT-%s-%02d", strings.ReplaceAll(d.ip, ".", ""), p.idx))
			if p.speed >= 40000 {
				putStr("1.3.6.1.4.1.2011.5.25.31.1.1.3.1.12."+s, "QSFP-40G-LR4")
			} else {
				putStr("1.3.6.1.4.1.2011.5.25.31.1.1.3.1.12."+s, "OSX010000-10G")
			}
		}
		// PoE 接入交换机为下挂 AP/话机/摄像头端口模拟真实供电功率
		if isPoESwitch && p.ifType == 6 && p.speed <= 2500 && !p.operDown && p.idx <= 8 {
			var mw int64
			switch vid {
			case 30:
				mw = 13800 // AP 13.8W
			case 20:
				mw = 6500 // IP Phone 6.5W
			case 40:
				mw = 9200 // Camera 9.2W
			}
			if mw > 0 {
				putInt("1.3.6.1.2.1.105.1.1.1.6.1."+s, 3) // deliveringPower(3)
				putInt("1.3.6.1.4.1.2011.5.25.195.3.1.15."+s, mw)
				poeTotalMw += mw
			} else {
				putInt("1.3.6.1.2.1.105.1.1.1.6.1."+s, 2) // searching(2)
			}
		}
	}
	if isPoESwitch {
		putInt("1.3.6.1.2.1.105.1.3.1.1.2.1", 370) // 370W PoE 电源预算
		putInt("1.3.6.1.2.1.105.1.3.1.1.4.1", (poeTotalMw+999)/1000)
	}

	// 防火墙 / 核心交换机模拟 VRRP 双机与三层路由表
	if strings.Contains(lowerDescr, "usg") || strings.Contains(lowerDescr, "fw") || strings.Contains(lowerDescr, "core") || strings.Contains(lowerDescr, "ce68") {
		state := int64(3) // master
		pri := int64(120)
		if strings.HasSuffix(d.name, "02") || strings.Contains(strings.ToLower(d.name), "bak") {
			state = 2 // backup
			pri = 100
		}
		putInt("1.3.6.1.2.1.68.1.3.1.3.1.10", state)
		putInt("1.3.6.1.2.1.68.1.3.1.5.1.10", pri)
		putStr("1.3.6.1.2.1.68.1.3.1.7.1.10", "10.255.0.254")

		routes := []struct {
			dest, mask, nh string
			ifIdx, proto   int64
		}{
			{"0.0.0.0", "0.0.0.0", "10.255.0.1", 1, 3},
			{"10.255.10.0", "255.255.255.0", "10.255.0.2", 1, 2},
			{"10.255.20.0", "255.255.255.0", "10.255.0.3", 1, 13},
			{"10.255.30.0", "255.255.255.0", "10.255.30.1", 1, 13},
			{"10.255.40.0", "255.255.255.0", "10.255.40.1", 1, 14},
		}
		for _, rt := range routes {
			putStr("1.3.6.1.2.1.4.21.1.1."+rt.dest, rt.dest)
			putStr("1.3.6.1.2.1.4.21.1.11."+rt.dest, rt.mask)
			putStr("1.3.6.1.2.1.4.21.1.7."+rt.dest, rt.nh)
			putInt("1.3.6.1.2.1.4.21.1.2."+rt.dest, rt.ifIdx)
			putInt("1.3.6.1.2.1.4.21.1.3."+rt.dest, 10)
			putInt("1.3.6.1.2.1.4.21.1.9."+rt.dest, rt.proto)
		}
	}

	// 无线控制器(AC)模拟独立无线 AP 台账
	if strings.Contains(lowerDescr, "ac6") || strings.Contains(lowerDescr, "wlan") || strings.Contains(strings.ToLower(d.name), "ac-") {
		aps := []struct {
			mac, name, ip, model, group string
			users, status               int64
		}{
			{"48:0f:cf:80:01:01", "AP-RD-3F-East", "10.255.21.151", "AirEngine5761-11", "RD-Office", 18, 8},
			{"48:0f:cf:80:01:02", "AP-RD-4F-West", "10.255.21.152", "AirEngine5761-11", "RD-Office", 14, 8},
			{"48:0f:cf:80:01:03", "AP-ConfRoom-VIP", "10.255.21.153", "AirEngine6761-21T", "VIP-Area", 6, 8},
		}
		for idx, ap := range aps {
			dec := macToDecOID(ap.mac)
			putStr("1.3.6.1.4.1.2011.6.139.13.3.3.1.4."+dec, ap.name)
			putStr("1.3.6.1.4.1.2011.6.139.13.3.3.1.5."+dec, ap.group)
			putStr("1.3.6.1.4.1.2011.6.139.13.3.3.1.3."+dec, ap.model)
			putStr("1.3.6.1.4.1.2011.6.139.13.3.3.1.2."+dec, fmt.Sprintf("2150084AP%04d", idx+1))
			putStr("1.3.6.1.4.1.2011.6.139.13.3.3.1.13."+dec, ap.ip)
			putInt("1.3.6.1.4.1.2011.6.139.13.3.3.1.44."+dec, ap.users)
			putInt("1.3.6.1.4.1.2011.6.139.13.3.3.1.6."+dec, ap.status)
			putInt("1.3.6.1.4.1.2011.6.139.13.3.3.1.19."+dec, 86400*7)
		}
	}

	return m
}

func mustMAC(s string) []byte {
	b, _ := hex.DecodeString(strings.ReplaceAll(s, ":", ""))
	return b
}

func macToDecOID(s string) string {
	b := mustMAC(s)
	parts := make([]string, len(b))
	for i, x := range b {
		parts[i] = strconv.Itoa(int(x))
	}
	return strings.Join(parts, ".")
}
