package sim

import (
	"fmt"

	"hoptrace/internal/data/snmpx"
)

// buildEnterpriseNetwork 构建多站点企业级模拟网络，用于本地全功能测试与 3D 机柜/拓扑可视化。
// 网段规划（与 10.255.0.0/24 回归测试网段完全隔离，不影响现有 e2e_test）：
//   - 10.255.10.0/24  北京总部核心机房 (14 台设备, 6 个 42U 机柜 A01-A03 / B01-B03)
//   - 10.255.20.0/24  北京研发办公区   (6 台设备, 3 个 24U 机柜 F3-R1 / F4-R1 / F5-R1)
//   - 10.255.30.0/24  上海分支机构     (5 台设备, 2 个 42U 机柜 SH-A01 / SH-A02)
//   - 10.255.40.0/24  深圳分支机构     (4 台设备, 2 个 24U 机柜 SZ-A01 / SZ-A02)
func buildEnterpriseNetwork() map[string]map[string]snmpx.PDU {
	// 机房上架服务器 MAC (Supermicro / Dell / Huawei / HPE OUI)
	const (
		// 北京核心机房 A02
		macK8sM1 = "f8:bc:12:50:01:01" // Dell
		macK8sM2 = "f8:bc:12:50:01:02" // Dell
		macK8sW1 = "f8:bc:12:50:01:03" // Dell
		macK8sW2 = "0c:c4:7a:50:01:04" // Supermicro
		macDBPri = "48:0f:cf:50:01:05" // Huawei
		macDBRep = "48:0f:cf:50:01:06" // Huawei
		// 北京核心机房 A03
		macSAN1  = "48:0f:cf:50:02:01" // Huawei
		macSAN2  = "48:0f:cf:50:02:02" // Huawei
		macESXi1 = "3c:d9:2b:50:02:03" // HPE
		macESXi2 = "3c:d9:2b:50:02:04" // HPE
		macNAS1  = "0c:c4:7a:50:02:05" // Supermicro
		// 北京核心机房 B01
		macGitLab = "f8:bc:12:50:03:01" // Dell
		macProm   = "0c:c4:7a:50:03:02" // Supermicro
		macJump   = "f8:bc:12:50:03:03" // Dell
		macDNS    = "48:0f:cf:50:03:04" // Huawei
		// 北京核心机房 B02
		macGPU1  = "0c:c4:7a:50:04:01" // Supermicro
		macGPU2  = "0c:c4:7a:50:04:02" // Supermicro
		macCH1   = "f8:bc:12:50:04:03" // Dell
		macKafka = "f8:bc:12:50:04:04" // Dell
		// 北京核心机房 B03 (DMZ)
		macWeb1 = "f8:bc:12:50:05:01" // Dell
		macWeb2 = "f8:bc:12:50:05:02" // Dell
		macAPI1 = "f8:bc:12:50:05:03" // Dell

		// 北京研发办公区 (上架服务器 + 办公终端)
		macRDBuild  = "0c:c4:7a:21:01:01" // Supermicro
		macRDTest   = "f8:bc:12:21:02:01" // Dell
		macRDPrintS = "48:0f:cf:21:03:01" // Huawei
		macRDPC1    = "3c:97:0e:21:10:01" // Lenovo
		macRDPC2    = "f0:18:98:21:10:02" // Apple
		macRDPhone1 = "00:15:65:21:10:03" // Yealink
		macRDAP1    = "78:8a:20:21:10:04" // Ubiquiti
		macRDPrt1   = "00:1e:8f:21:10:05" // Canon
		macRDCam1   = "c0:56:e3:21:10:06" // Hikvision
		macRDMac1   = "f0:18:98:21:20:01" // Apple
		macRDMac2   = "f0:18:98:21:20:02" // Apple
		macRDQAPC1  = "f8:bc:12:21:20:03" // Dell
		macRDAP2    = "78:8a:20:21:20:04" // Ubiquiti
		macRDConfPh = "00:15:65:21:30:01" // Yealink
		macRDCam2   = "c0:56:e3:21:30:02" // Hikvision

		// 上海分支机构
		macSHApp   = "f8:bc:12:31:01:01" // Dell
		macSHCache = "0c:c4:7a:31:01:02" // Supermicro
		macSHAD    = "3c:d9:2b:31:01:03" // HPE
		macSHPC1   = "3c:97:0e:31:10:01" // Lenovo
		macSHPhone = "00:15:65:31:10:02" // Yealink
		macSHAP1   = "78:8a:20:31:10:03" // Ubiquiti
		macSHPC2   = "f0:18:98:31:10:04" // Apple
		macSHPrt1  = "00:1e:8f:31:10:05" // Canon
		macSHCam1  = "c0:56:e3:31:10:06" // Hikvision

		// 深圳分支机构
		macSZEdge  = "0c:c4:7a:41:01:01" // Supermicro
		macSZIoT   = "48:0f:cf:41:01:02" // Huawei
		macSZPC1   = "f8:bc:12:41:10:01" // Dell
		macSZAP1   = "78:8a:20:41:10:02" // Ubiquiti
		macSZPhone = "00:15:65:41:10:03" // Yealink
		macSZCam1  = "c0:56:e3:41:10:04" // Hikvision
	)

	bjArps := []simARP{
		{1, "10.255.50.11", macK8sM1},
		{1, "10.255.50.12", macK8sM2},
		{1, "10.255.50.13", macK8sW1},
		{1, "10.255.50.14", macK8sW2},
		{1, "10.255.50.21", macDBPri},
		{1, "10.255.50.22", macDBRep},
		{1, "10.255.50.31", macSAN1},
		{1, "10.255.50.32", macSAN2},
		{1, "10.255.50.41", macESXi1},
		{1, "10.255.50.42", macESXi2},
		{1, "10.255.50.45", macNAS1},
		{1, "10.255.50.51", macGitLab},
		{1, "10.255.50.52", macProm},
		{1, "10.255.50.53", macJump},
		{1, "10.255.50.54", macDNS},
		{1, "10.255.50.61", macGPU1},
		{1, "10.255.50.62", macGPU2},
		{1, "10.255.50.63", macCH1},
		{1, "10.255.50.64", macKafka},
		{1, "10.255.50.71", macWeb1},
		{1, "10.255.50.72", macWeb2},
		{1, "10.255.50.73", macAPI1},
	}

	rdArps := []simARP{
		{1, "10.255.21.11", macRDBuild},
		{1, "10.255.21.21", macRDTest},
		{1, "10.255.21.31", macRDPrintS},
		{1, "10.255.21.101", macRDPC1},
		{1, "10.255.21.102", macRDPC2},
		{1, "10.255.21.103", macRDPhone1},
		{1, "10.255.21.104", macRDAP1},
		{1, "10.255.21.105", macRDPrt1},
		{1, "10.255.21.106", macRDCam1},
		{1, "10.255.21.201", macRDMac1},
		{1, "10.255.21.202", macRDMac2},
		{1, "10.255.21.203", macRDQAPC1},
		{1, "10.255.21.204", macRDAP2},
		{1, "10.255.21.231", macRDConfPh},
		{1, "10.255.21.232", macRDCam2},
	}

	shArps := []simARP{
		{1, "10.255.31.11", macSHApp},
		{1, "10.255.31.12", macSHCache},
		{1, "10.255.31.13", macSHAD},
		{1, "10.255.31.101", macSHPC1},
		{1, "10.255.31.102", macSHPhone},
		{1, "10.255.31.103", macSHAP1},
		{1, "10.255.31.104", macSHPC2},
		{1, "10.255.31.105", macSHPrt1},
		{1, "10.255.31.106", macSHCam1},
	}

	szArps := []simARP{
		{1, "10.255.41.11", macSZEdge},
		{1, "10.255.41.12", macSZIoT},
		{1, "10.255.41.101", macSZPC1},
		{1, "10.255.41.102", macSZAP1},
		{1, "10.255.41.103", macSZPhone},
		{1, "10.255.41.104", macSZCam1},
	}

	// 辅助生成批量接入/汇聚端口，让 3D 面板端口灯更丰满
	genGEPorts := func(macPrefix string, count int, upUntil int, aliases map[int]string) []simPort {
		out := make([]simPort, 0, count)
		for i := 1; i <= count; i++ {
			out = append(out, simPort{
				idx:       i,
				name:      fmt.Sprintf("GigabitEthernet0/0/%d", i),
				ifType:    6,
				speed:     1000,
				mac:       fmt.Sprintf("%s:%02x", macPrefix, i),
				alias:     aliases[i],
				operDown:  i > upUntil && aliases[i] == "",
				inOctets:  uint64(i) * 1_800_000_000,
				outOctets: uint64(i) * 2_400_000_000,
			})
		}
		return out
	}

	devs := []simDev{
		// ==================== Site 1: 北京总部核心机房 ====================
		{
			ip: "10.255.10.1", name: "BJ-FW-Edge-01", loc: "北京总部核心机房-A01",
			oid:    "1.3.6.1.4.1.2011.2.82.1",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (USG6585E V600R007C20SPC500)",
			serial: "2102352USG10BJ000001", stack: 1, cpu: 28, mem: 46, temp: 41,
			chass: "48:0f:cf:10:01:00",
			ports: []simPort{
				{idx: 1, name: "GigabitEthernet1/0/1", ifType: 6, speed: 1000, mac: "48:0f:cf:10:01:01", alias: "WAN-ChinaUnicom-1G"},
				{idx: 2, name: "GigabitEthernet1/0/2", ifType: 6, speed: 1000, mac: "48:0f:cf:10:01:02", alias: "WAN-ChinaTelecom-1G"},
				{idx: 3, name: "GigabitEthernet1/0/3", ifType: 6, speed: 1000, mac: "48:0f:cf:10:01:03", operDown: true},
				{idx: 4, name: "GigabitEthernet1/0/4", ifType: 6, speed: 1000, mac: "48:0f:cf:10:01:04", operDown: true},
				{idx: 11, name: "XGigabitEthernet1/0/1", ifType: 6, speed: 10000, mac: "48:0f:cf:10:01:11", alias: "To-BJ-SW-Core-01"},
				{idx: 12, name: "XGigabitEthernet1/0/2", ifType: 6, speed: 10000, mac: "48:0f:cf:10:01:12", alias: "HA-Heartbeat-FW02"},
			},
			lldp: []simLLDP{
				{11, "48:0f:cf:10:03:00", "XGigabitEthernet1/0/1", "BJ-SW-Core-01", "Huawei CE12804", "10.255.10.3", 0x28},
				{12, "48:0f:cf:10:02:00", "XGigabitEthernet1/0/2", "BJ-FW-Edge-02", "Huawei USG6585E", "10.255.10.2", 0x08},
			},
			arp: bjArps,
		},
		{
			ip: "10.255.10.2", name: "BJ-FW-Edge-02", loc: "北京总部核心机房-A01",
			oid:    "1.3.6.1.4.1.2011.2.82.1",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (USG6585E V600R007C20SPC500)",
			serial: "2102352USG10BJ000002", stack: 1, cpu: 19, mem: 41, temp: 39,
			chass: "48:0f:cf:10:02:00",
			ports: []simPort{
				{idx: 1, name: "GigabitEthernet1/0/1", ifType: 6, speed: 1000, mac: "48:0f:cf:10:02:01", alias: "WAN-Backup-1G"},
				{idx: 2, name: "GigabitEthernet1/0/2", ifType: 6, speed: 1000, mac: "48:0f:cf:10:02:02", operDown: true},
				{idx: 11, name: "XGigabitEthernet1/0/1", ifType: 6, speed: 10000, mac: "48:0f:cf:10:02:11", alias: "To-BJ-SW-Core-02"},
				{idx: 12, name: "XGigabitEthernet1/0/2", ifType: 6, speed: 10000, mac: "48:0f:cf:10:02:12", alias: "HA-Heartbeat-FW01"},
			},
			lldp: []simLLDP{
				{11, "48:0f:cf:10:04:00", "XGigabitEthernet1/0/1", "BJ-SW-Core-02", "Huawei CE12804", "10.255.10.4", 0x28},
				{12, "48:0f:cf:10:01:00", "XGigabitEthernet1/0/2", "BJ-FW-Edge-01", "Huawei USG6585E", "10.255.10.1", 0x08},
			},
			arp: bjArps,
		},
		{
			ip: "10.255.10.3", name: "BJ-SW-Core-01", loc: "北京总部核心机房-A01",
			oid:    "1.3.6.1.4.1.2011.2.239.12",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 8.191 (CE12804 V200R019C10SPC800)",
			serial: "2102351CE128BJ000003", stack: 2, cpu: 31, mem: 54, temp: 43,
			chass: "48:0f:cf:10:03:00",
			ports: []simPort{
				{idx: 1, name: "XGigabitEthernet1/0/1", ifType: 6, speed: 10000, mac: "48:0f:cf:10:03:01", alias: "To-BJ-FW-Edge-01"},
				{idx: 2, name: "XGigabitEthernet1/0/2", ifType: 6, speed: 10000, mac: "48:0f:cf:10:03:02", alias: "To-BJ-AC-WLAN-01"},
				{idx: 3, name: "XGigabitEthernet1/0/3", ifType: 6, speed: 10000, mac: "48:0f:cf:10:03:03", alias: "To-BJ-RTR-WAN-01"},
				{idx: 4, name: "XGigabitEthernet1/0/4", ifType: 6, speed: 10000, mac: "48:0f:cf:10:03:04", operDown: true},
				{idx: 21, name: "XGigabitEthernet2/0/1", ifType: 6, speed: 10000, mac: "48:0f:cf:10:03:21", alias: "To-BJ-SW-ToR-B01"},
				{idx: 22, name: "XGigabitEthernet2/0/2", ifType: 6, speed: 10000, mac: "48:0f:cf:10:03:22", alias: "To-BJ-FW-DMZ-01"},
				{idx: 23, name: "XGigabitEthernet2/0/3", ifType: 6, speed: 10000, mac: "48:0f:cf:10:03:23", operDown: true},
				{idx: 31, name: "40GE3/0/1", ifType: 6, speed: 40000, mac: "48:0f:cf:10:03:31", alias: "M-LAG-PeerLink-Core02"},
				{idx: 32, name: "40GE3/0/2", ifType: 6, speed: 40000, mac: "48:0f:cf:10:03:32", alias: "To-BJ-SW-ToR-A02"},
				{idx: 33, name: "40GE3/0/3", ifType: 6, speed: 40000, mac: "48:0f:cf:10:03:33", alias: "To-BJ-SW-ToR-A03"},
				{idx: 34, name: "40GE3/0/4", ifType: 6, speed: 40000, mac: "48:0f:cf:10:03:34", alias: "To-BJ-SW-ToR-B02"},
			},
			lldp: []simLLDP{
				{1, "48:0f:cf:10:01:00", "XGigabitEthernet1/0/1", "BJ-FW-Edge-01", "Huawei USG6585E", "10.255.10.1", 0x08},
				{2, "48:0f:cf:10:05:00", "XGigabitEthernet0/0/1", "BJ-AC-WLAN-01", "Huawei AC6805", "10.255.10.5", 0x28},
				{3, "48:0f:cf:10:06:00", "XGigabitEthernet0/0/1", "BJ-RTR-WAN-01", "Huawei NE40E-X3A", "10.255.10.6", 0x08},
				{21, "58:66:ba:10:21:00", "XGigabitEthernet0/0/1", "BJ-SW-ToR-B01", "H3C S6850-56HF", "10.255.10.21", 0x20},
				{22, "48:0f:cf:10:24:00", "XGigabitEthernet1/0/1", "BJ-FW-DMZ-01", "Huawei USG6555E", "10.255.10.24", 0x08},
				{31, "48:0f:cf:10:04:00", "40GE3/0/1", "BJ-SW-Core-02", "Huawei CE12804", "10.255.10.4", 0x28},
				{32, "48:0f:cf:10:11:00", "40GE0/0/1", "BJ-SW-ToR-A02", "Huawei CE6865", "10.255.10.11", 0x20},
				{33, "48:0f:cf:10:13:00", "40GE0/0/1", "BJ-SW-ToR-A03", "Huawei CE6865", "10.255.10.13", 0x20},
				{34, "48:0f:cf:10:23:00", "40GE0/0/1", "BJ-SW-ToR-B02", "Huawei CE6881", "10.255.10.23", 0x20},
			},
			arp: bjArps,
		},
		{
			ip: "10.255.10.4", name: "BJ-SW-Core-02", loc: "北京总部核心机房-A01",
			oid:    "1.3.6.1.4.1.2011.2.239.12",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 8.191 (CE12804 V200R019C10SPC800)",
			serial: "2102351CE128BJ000004", stack: 2, cpu: 27, mem: 49, temp: 42,
			chass: "48:0f:cf:10:04:00",
			ports: []simPort{
				{idx: 1, name: "XGigabitEthernet1/0/1", ifType: 6, speed: 10000, mac: "48:0f:cf:10:04:01", alias: "To-BJ-FW-Edge-02"},
				{idx: 2, name: "XGigabitEthernet1/0/2", ifType: 6, speed: 10000, mac: "48:0f:cf:10:04:02", alias: "To-BJ-AC-WLAN-01"},
				{idx: 3, name: "XGigabitEthernet1/0/3", ifType: 6, speed: 10000, mac: "48:0f:cf:10:04:03", alias: "To-BJ-RTR-WAN-01"},
				{idx: 21, name: "XGigabitEthernet2/0/1", ifType: 6, speed: 10000, mac: "48:0f:cf:10:04:21", alias: "To-BJ-SW-ToR-B01"},
				{idx: 31, name: "40GE3/0/1", ifType: 6, speed: 40000, mac: "48:0f:cf:10:04:31", alias: "M-LAG-PeerLink-Core01"},
				{idx: 32, name: "40GE3/0/2", ifType: 6, speed: 40000, mac: "48:0f:cf:10:04:32", alias: "To-BJ-SW-ToR-A02"},
				{idx: 33, name: "40GE3/0/3", ifType: 6, speed: 40000, mac: "48:0f:cf:10:04:33", alias: "To-BJ-SW-ToR-A03"},
				{idx: 34, name: "40GE3/0/4", ifType: 6, speed: 40000, mac: "48:0f:cf:10:04:34", alias: "To-BJ-SW-ToR-B02"},
			},
			lldp: []simLLDP{
				{1, "48:0f:cf:10:02:00", "XGigabitEthernet1/0/1", "BJ-FW-Edge-02", "Huawei USG6585E", "10.255.10.2", 0x08},
				{2, "48:0f:cf:10:05:00", "XGigabitEthernet0/0/2", "BJ-AC-WLAN-01", "Huawei AC6805", "10.255.10.5", 0x28},
				{3, "48:0f:cf:10:06:00", "XGigabitEthernet0/0/2", "BJ-RTR-WAN-01", "Huawei NE40E-X3A", "10.255.10.6", 0x08},
				{21, "58:66:ba:10:21:00", "XGigabitEthernet0/0/2", "BJ-SW-ToR-B01", "H3C S6850-56HF", "10.255.10.21", 0x20},
				{31, "48:0f:cf:10:03:00", "40GE3/0/1", "BJ-SW-Core-01", "Huawei CE12804", "10.255.10.3", 0x28},
				{32, "48:0f:cf:10:11:00", "40GE0/0/2", "BJ-SW-ToR-A02", "Huawei CE6865", "10.255.10.11", 0x20},
				{33, "48:0f:cf:10:13:00", "40GE0/0/2", "BJ-SW-ToR-A03", "Huawei CE6865", "10.255.10.13", 0x20},
				{34, "48:0f:cf:10:23:00", "40GE0/0/2", "BJ-SW-ToR-B02", "Huawei CE6881", "10.255.10.23", 0x20},
			},
			arp: bjArps,
		},
		{
			ip: "10.255.10.5", name: "BJ-AC-WLAN-01", loc: "北京总部核心机房-A01",
			oid:    "1.3.6.1.4.1.2011.2.240.15",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (AC6805 V200R021C00SPC200)",
			serial: "2102355AC68BJ000005", stack: 1, cpu: 22, mem: 38, temp: 37,
			chass: "48:0f:cf:10:05:00",
			ports: []simPort{
				{idx: 1, name: "XGigabitEthernet0/0/1", ifType: 6, speed: 10000, mac: "48:0f:cf:10:05:01", alias: "To-BJ-SW-Core-01"},
				{idx: 2, name: "XGigabitEthernet0/0/2", ifType: 6, speed: 10000, mac: "48:0f:cf:10:05:02", alias: "To-BJ-SW-Core-02"},
				{idx: 3, name: "GigabitEthernet0/0/1", ifType: 6, speed: 1000, mac: "48:0f:cf:10:05:03", alias: "Mgmt"},
			},
			lldp: []simLLDP{
				{1, "48:0f:cf:10:03:00", "XGigabitEthernet1/0/2", "BJ-SW-Core-01", "Huawei CE12804", "10.255.10.3", 0x28},
				{2, "48:0f:cf:10:04:00", "XGigabitEthernet1/0/2", "BJ-SW-Core-02", "Huawei CE12804", "10.255.10.4", 0x28},
			},
		},
		{
			ip: "10.255.10.6", name: "BJ-RTR-WAN-01", loc: "北京总部核心机房-A01",
			oid:    "1.3.6.1.4.1.2011.2.62.2",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 8.180 (NE40E-X3A V800R012C00SPC300)",
			serial: "2102356NE40BJ000006", stack: 1, cpu: 26, mem: 44, temp: 40,
			chass: "48:0f:cf:10:06:00",
			ports: []simPort{
				{idx: 1, name: "XGigabitEthernet0/0/1", ifType: 6, speed: 10000, mac: "48:0f:cf:10:06:01", alias: "To-BJ-SW-Core-01"},
				{idx: 2, name: "XGigabitEthernet0/0/2", ifType: 6, speed: 10000, mac: "48:0f:cf:10:06:02", alias: "To-BJ-SW-Core-02"},
				{idx: 3, name: "XGigabitEthernet0/0/3", ifType: 6, speed: 10000, mac: "48:0f:cf:10:06:03", alias: "Fiber-To-RD-Office"},
				{idx: 11, name: "GigabitEthernet0/0/1", ifType: 6, speed: 1000, mac: "48:0f:cf:10:06:11", alias: "MPLS-WAN-Shanghai"},
				{idx: 12, name: "GigabitEthernet0/0/2", ifType: 6, speed: 1000, mac: "48:0f:cf:10:06:12", alias: "MPLS-WAN-Shenzhen"},
			},
			lldp: []simLLDP{
				{1, "48:0f:cf:10:03:00", "XGigabitEthernet1/0/3", "BJ-SW-Core-01", "Huawei CE12804", "10.255.10.3", 0x28},
				{2, "48:0f:cf:10:04:00", "XGigabitEthernet1/0/3", "BJ-SW-Core-02", "Huawei CE12804", "10.255.10.4", 0x28},
				{3, "48:0f:cf:20:01:00", "XGigabitEthernet0/0/1", "RD-SW-Agg-01", "Huawei S5735-S24T4X", "10.255.20.1", 0x20},
				{11, "48:0f:cf:30:01:00", "GigabitEthernet1/0/1", "SH-FW-Edge-01", "Huawei USG6510E", "10.255.30.1", 0x08},
				{12, "48:0f:cf:40:01:00", "GigabitEthernet1/0/1", "SZ-FW-Edge-01", "Huawei USG6510E", "10.255.40.1", 0x08},
			},
		},
		{
			ip: "10.255.10.11", name: "BJ-SW-ToR-A02", loc: "北京总部核心机房-A02",
			oid:    "1.3.6.1.4.1.2011.2.239.25",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 8.191 (CE6865-48S8CQ-EI V200R019C10SPC800)",
			serial: "2102351CE68BJ000011", stack: 1, cpu: 23, mem: 45, temp: 38,
			chass: "48:0f:cf:10:11:00",
			ports: append(
				genGEPorts("48:0f:cf:10:11", 24, 6, map[int]string{
					1: "K8S-Master-01", 2: "K8S-Master-02", 3: "K8S-Worker-01",
					4: "K8S-Worker-02", 5: "DB-Primary-01", 6: "DB-Replica-01",
					24: "To-BJ-SW-Mgmt-A02",
				}),
				simPort{idx: 41, name: "40GE0/0/1", ifType: 6, speed: 40000, mac: "48:0f:cf:10:11:41", alias: "Uplink-Core-01"},
				simPort{idx: 42, name: "40GE0/0/2", ifType: 6, speed: 40000, mac: "48:0f:cf:10:11:42", alias: "Uplink-Core-02"},
			),
			lldp: []simLLDP{
				{41, "48:0f:cf:10:03:00", "40GE3/0/2", "BJ-SW-Core-01", "Huawei CE12804", "10.255.10.3", 0x28},
				{42, "48:0f:cf:10:04:00", "40GE3/0/2", "BJ-SW-Core-02", "Huawei CE12804", "10.255.10.4", 0x28},
				{24, "48:0f:cf:10:12:00", "GigabitEthernet0/0/24", "BJ-SW-Mgmt-A02", "Huawei S5735", "10.255.10.12", 0x20},
			},
			fdb: []simFDB{
				{50, macK8sM1, 1}, {50, macK8sM2, 2}, {50, macK8sW1, 3},
				{50, macK8sW2, 4}, {50, macDBPri, 5}, {50, macDBRep, 6},
			},
		},
		{
			ip: "10.255.10.12", name: "BJ-SW-Mgmt-A02", loc: "北京总部核心机房-A02",
			oid:    "1.3.6.1.4.1.2011.2.23.600",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (S5735-S24T4X V200R021C00SPC100)",
			serial: "2102353S57BJ000012", stack: 1, cpu: 11, mem: 29, temp: 34,
			chass: "48:0f:cf:10:12:00",
			ports: genGEPorts("48:0f:cf:10:12", 24, 6, map[int]string{
				1: "iDRAC-K8S-M1", 2: "iDRAC-K8S-M2", 3: "iDRAC-K8S-W1", 4: "IPMI-K8S-W2",
				5: "iBMC-DB-Pri", 6: "iBMC-DB-Rep", 24: "Uplink-ToR-A02",
			}),
			lldp: []simLLDP{
				{24, "48:0f:cf:10:11:00", "GigabitEthernet0/0/24", "BJ-SW-ToR-A02", "Huawei CE6865", "10.255.10.11", 0x20},
			},
		},
		{
			ip: "10.255.10.13", name: "BJ-SW-ToR-A03", loc: "北京总部核心机房-A03",
			oid:    "1.3.6.1.4.1.2011.2.239.25",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 8.191 (CE6865-48S8CQ-EI V200R019C10SPC800)",
			serial: "2102351CE68BJ000013", stack: 1, cpu: 36, mem: 58, temp: 46,
			chass: "48:0f:cf:10:13:00",
			ports: append(
				genGEPorts("48:0f:cf:10:13", 24, 5, map[int]string{
					1: "SAN-Storage-01", 2: "SAN-Storage-02", 3: "VMware-ESXi-01",
					4: "VMware-ESXi-02", 5: "Backup-NAS-01",
				}),
				simPort{idx: 41, name: "40GE0/0/1", ifType: 6, speed: 40000, mac: "48:0f:cf:10:13:41", alias: "Uplink-Core-01"},
				simPort{idx: 42, name: "40GE0/0/2", ifType: 6, speed: 40000, mac: "48:0f:cf:10:13:42", alias: "Uplink-Core-02"},
			),
			lldp: []simLLDP{
				{41, "48:0f:cf:10:03:00", "40GE3/0/3", "BJ-SW-Core-01", "Huawei CE12804", "10.255.10.3", 0x28},
				{42, "48:0f:cf:10:04:00", "40GE3/0/3", "BJ-SW-Core-02", "Huawei CE12804", "10.255.10.4", 0x28},
			},
			fdb: []simFDB{
				{50, macSAN1, 1}, {50, macSAN2, 2}, {50, macESXi1, 3},
				{50, macESXi2, 4}, {50, macNAS1, 5},
			},
		},
		{
			ip: "10.255.10.21", name: "BJ-SW-ToR-B01", loc: "北京总部核心机房-B01",
			oid:    "1.3.6.1.4.1.25506.1.1200",
			descr:  "H3C Comware Platform Software, Software Version 7.1.070, Release 6616P01 H3C S6850-56HF",
			serial: "219801A1H3CBJ000021", stack: 1, cpu: 20, mem: 42, temp: 36,
			chass: "58:66:ba:10:21:00",
			ports: append(
				genGEPorts("58:66:ba:10:21", 24, 4, map[int]string{
					1: "GitLab-CI-01", 2: "Monitor-Prom-01", 3: "JumpServer-01", 4: "DNS-DHCP-01",
					24: "To-BJ-SW-Acc-B01",
				}),
				simPort{idx: 41, name: "XGigabitEthernet0/0/1", ifType: 6, speed: 10000, mac: "58:66:ba:10:21:41", alias: "Uplink-Core-01"},
				simPort{idx: 42, name: "XGigabitEthernet0/0/2", ifType: 6, speed: 10000, mac: "58:66:ba:10:21:42", alias: "Uplink-Core-02"},
			),
			lldp: []simLLDP{
				{41, "48:0f:cf:10:03:00", "XGigabitEthernet2/0/1", "BJ-SW-Core-01", "Huawei CE12804", "10.255.10.3", 0x28},
				{42, "48:0f:cf:10:04:00", "XGigabitEthernet2/0/1", "BJ-SW-Core-02", "Huawei CE12804", "10.255.10.4", 0x28},
				{24, "48:0f:cf:10:22:00", "GigabitEthernet0/0/24", "BJ-SW-Acc-B01", "Huawei S5720", "10.255.10.22", 0x20},
			},
			fdb: []simFDB{
				{50, macGitLab, 1}, {50, macProm, 2}, {50, macJump, 3}, {50, macDNS, 4},
			},
		},
		{
			ip: "10.255.10.22", name: "BJ-SW-Acc-B01", loc: "北京总部核心机房-B01",
			oid:    "1.3.6.1.4.1.2011.2.23.380",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (S5720-28P-LI-AC V200R011C10SPC600)",
			serial: "2102354S57BJ000022", stack: 1, cpu: 13, mem: 31, temp: 33,
			chass: "48:0f:cf:10:22:00",
			ports: genGEPorts("48:0f:cf:10:22", 24, 3, map[int]string{
				1: "KVM-Console-B01", 2: "PDU-B01-A", 3: "PDU-B01-B", 24: "Uplink-ToR-B01",
			}),
			lldp: []simLLDP{
				{24, "58:66:ba:10:21:00", "GigabitEthernet0/0/24", "BJ-SW-ToR-B01", "H3C S6850-56HF", "10.255.10.21", 0x20},
			},
		},
		{
			ip: "10.255.10.23", name: "BJ-SW-ToR-B02", loc: "北京总部核心机房-B02",
			oid:    "1.3.6.1.4.1.2011.2.239.30",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 8.191 (CE6881-48S6CQ V200R019C10SPC800)",
			serial: "2102351CE68BJ000023", stack: 1, cpu: 42, mem: 61, temp: 44,
			chass: "48:0f:cf:10:23:00",
			ports: append(
				genGEPorts("48:0f:cf:10:23", 24, 4, map[int]string{
					1: "GPU-Node-01", 2: "GPU-Node-02", 3: "ClickHouse-01", 4: "Kafka-Broker-01",
				}),
				simPort{idx: 41, name: "40GE0/0/1", ifType: 6, speed: 40000, mac: "48:0f:cf:10:23:41", alias: "Uplink-Core-01"},
				simPort{idx: 42, name: "40GE0/0/2", ifType: 6, speed: 40000, mac: "48:0f:cf:10:23:42", alias: "Uplink-Core-02"},
			),
			lldp: []simLLDP{
				{41, "48:0f:cf:10:03:00", "40GE3/0/4", "BJ-SW-Core-01", "Huawei CE12804", "10.255.10.3", 0x28},
				{42, "48:0f:cf:10:04:00", "40GE3/0/4", "BJ-SW-Core-02", "Huawei CE12804", "10.255.10.4", 0x28},
			},
			fdb: []simFDB{
				{50, macGPU1, 1}, {50, macGPU2, 2}, {50, macCH1, 3}, {50, macKafka, 4},
			},
		},
		{
			ip: "10.255.10.24", name: "BJ-FW-DMZ-01", loc: "北京总部核心机房-B03",
			oid:    "1.3.6.1.4.1.2011.2.82.2",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (USG6555E V600R007C20SPC500)",
			serial: "2102352USG10BJ000024", stack: 1, cpu: 25, mem: 47, temp: 39,
			chass: "48:0f:cf:10:24:00",
			ports: []simPort{
				{idx: 1, name: "GigabitEthernet1/0/1", ifType: 6, speed: 1000, mac: "48:0f:cf:10:24:01", alias: "DMZ-WAN"},
				{idx: 2, name: "GigabitEthernet1/0/2", ifType: 6, speed: 1000, mac: "48:0f:cf:10:24:02", alias: "To-BJ-SW-DMZ-01"},
				{idx: 11, name: "XGigabitEthernet1/0/1", ifType: 6, speed: 10000, mac: "48:0f:cf:10:24:11", alias: "To-BJ-SW-Core-01"},
			},
			lldp: []simLLDP{
				{11, "48:0f:cf:10:03:00", "XGigabitEthernet2/0/2", "BJ-SW-Core-01", "Huawei CE12804", "10.255.10.3", 0x28},
				{2, "00:1b:d5:10:25:00", "GigabitEthernet0/0/24", "BJ-SW-DMZ-01", "Cisco C9300-24T", "10.255.10.25", 0x20},
			},
		},
		{
			ip: "10.255.10.25", name: "BJ-SW-DMZ-01", loc: "北京总部核心机房-B03",
			oid:    "1.3.6.1.4.1.9.1.2494",
			descr:  "Cisco IOS Software [Amsterdam], Catalyst L3 Switch Software (CAT9K_IOSXE), C9300-24T Version 17.3.4",
			serial: "FCW2512L0DMZ", stack: 1, cpu: 17, mem: 39, temp: 36,
			chass: "00:1b:d5:10:25:00",
			ports: genGEPorts("00:1b:d5:10:25", 24, 3, map[int]string{
				1: "Web-Gateway-01", 2: "Web-Gateway-02", 3: "API-Prod-01", 24: "Uplink-FW-DMZ-01",
			}),
			lldp: []simLLDP{
				{24, "48:0f:cf:10:24:00", "GigabitEthernet1/0/2", "BJ-FW-DMZ-01", "Huawei USG6555E", "10.255.10.24", 0x08},
			},
			fdb: []simFDB{
				{60, macWeb1, 1}, {60, macWeb2, 2}, {60, macAPI1, 3},
			},
		},

		// ==================== Site 2: 北京研发办公区 ====================
		{
			ip: "10.255.20.1", name: "RD-SW-Agg-01", loc: "北京研发办公区-F3-R1",
			oid:    "1.3.6.1.4.1.2011.2.23.600",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (S5735-S24T4X V200R021C00SPC100)",
			serial: "2102353S57RD000001", stack: 1, cpu: 21, mem: 43, temp: 36,
			chass: "48:0f:cf:20:01:00",
			ports: append(
				genGEPorts("48:0f:cf:20:01", 24, 2, map[int]string{
					1: "To-RD-SW-Acc-3F-A", 2: "To-RD-SW-Acc-3F-B",
				}),
				simPort{idx: 41, name: "XGigabitEthernet0/0/1", ifType: 6, speed: 10000, mac: "48:0f:cf:20:01:41", alias: "Uplink-BJ-RTR-WAN-01"},
				simPort{idx: 42, name: "XGigabitEthernet0/0/2", ifType: 6, speed: 10000, mac: "48:0f:cf:20:01:42", alias: "Fiber-To-4F-Rack"},
				simPort{idx: 43, name: "XGigabitEthernet0/0/3", ifType: 6, speed: 10000, mac: "48:0f:cf:20:01:43", alias: "Fiber-To-5F-Rack"},
				simPort{idx: 44, name: "XGigabitEthernet0/0/4", ifType: 6, speed: 10000, mac: "48:0f:cf:20:01:44", operDown: true},
			),
			lldp: []simLLDP{
				{41, "48:0f:cf:10:06:00", "XGigabitEthernet0/0/3", "BJ-RTR-WAN-01", "Huawei NE40E-X3A", "10.255.10.6", 0x08},
				{42, "58:66:ba:20:21:00", "XGigabitEthernet0/0/1", "RD-SW-Acc-4F-A", "H3C S5130S-28P-EI", "10.255.20.21", 0x20},
				{43, "00:d0:f8:20:31:00", "XGigabitEthernet0/0/1", "RD-SW-Acc-5F-A", "Ruijie RG-S2910-24GT4XS-E", "10.255.20.31", 0x20},
				{1, "48:0f:cf:20:11:00", "GigabitEthernet0/0/24", "RD-SW-Acc-3F-A", "Huawei S5720", "10.255.20.11", 0x20},
				{2, "48:0f:cf:20:12:00", "GigabitEthernet0/0/24", "RD-SW-Acc-3F-B", "Huawei S5720", "10.255.20.12", 0x20},
			},
			arp: rdArps,
		},
		{
			ip: "10.255.20.11", name: "RD-SW-Acc-3F-A", loc: "北京研发办公区-F3-R1",
			oid:    "1.3.6.1.4.1.2011.2.23.380",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (S5720-28P-LI-AC V200R011C10SPC600)",
			serial: "2102354S57RD000011", stack: 1, cpu: 15, mem: 33, temp: 34,
			chass: "48:0f:cf:20:11:00",
			ports: genGEPorts("48:0f:cf:20:11", 24, 4, map[int]string{
				1: "RD-Build-Srv-01", 2: "Desk-3F-01", 3: "Desk-3F-02", 4: "IPPhone-3F-Reception",
				24: "Uplink-RD-Agg-01",
			}),
			lldp: []simLLDP{
				{24, "48:0f:cf:20:01:00", "GigabitEthernet0/0/1", "RD-SW-Agg-01", "Huawei S5735", "10.255.20.1", 0x20},
				{4, macRDPhone1, "Port1", "IPPhone-3F-Reception", "Yealink SIP-T54W", "10.255.21.103", 0x04},
			},
			fdb: []simFDB{
				{21, macRDBuild, 1}, {21, macRDPC1, 2}, {21, macRDPC2, 3}, {22, macRDPhone1, 4},
			},
		},
		{
			ip: "10.255.20.12", name: "RD-SW-Acc-3F-B", loc: "北京研发办公区-F3-R1",
			oid:    "1.3.6.1.4.1.2011.2.23.380",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (S5720-28P-LI-AC V200R011C10SPC600)",
			serial: "2102354S57RD000012", stack: 1, cpu: 14, mem: 32, temp: 33,
			chass: "48:0f:cf:20:12:00",
			ports: genGEPorts("48:0f:cf:20:12", 24, 3, map[int]string{
				1: "AP-3F-Hall", 2: "Printer-3F-East", 3: "Cam-3F-Gate", 24: "Uplink-RD-Agg-01",
			}),
			lldp: []simLLDP{
				{24, "48:0f:cf:20:01:00", "GigabitEthernet0/0/2", "RD-SW-Agg-01", "Huawei S5735", "10.255.20.1", 0x20},
				{1, macRDAP1, "eth0", "AP-3F-Hall", "UniFi U6-Pro", "10.255.21.104", 0x10},
			},
			fdb: []simFDB{
				{23, macRDAP1, 1}, {21, macRDPrt1, 2}, {24, macRDCam1, 3},
			},
		},
		{
			ip: "10.255.20.21", name: "RD-SW-Acc-4F-A", loc: "北京研发办公区-F4-R1",
			oid:    "1.3.6.1.4.1.25506.1.1021",
			descr:  "H3C Comware Platform Software, Software Version 7.1.070, Release 6326P01 H3C S5130S-28P-EI",
			serial: "219801A1H3CRD000021", stack: 1, cpu: 18, mem: 36, temp: 35,
			chass: "58:66:ba:20:21:00",
			ports: append(
				genGEPorts("58:66:ba:20:21", 24, 3, map[int]string{
					1: "RD-Test-Env-01", 2: "MacBook-Arch-01", 3: "MacBook-Dev-02", 24: "To-RD-SW-Acc-4F-B",
				}),
				simPort{idx: 41, name: "XGigabitEthernet0/0/1", ifType: 6, speed: 10000, mac: "58:66:ba:20:21:41", alias: "Uplink-RD-Agg-01"},
			),
			lldp: []simLLDP{
				{41, "48:0f:cf:20:01:00", "XGigabitEthernet0/0/2", "RD-SW-Agg-01", "Huawei S5735", "10.255.20.1", 0x20},
				{24, "58:66:ba:20:22:00", "GigabitEthernet0/0/24", "RD-SW-Acc-4F-B", "H3C S5130S-28P-EI", "10.255.20.22", 0x20},
			},
			fdb: []simFDB{
				{21, macRDTest, 1}, {21, macRDMac1, 2}, {21, macRDMac2, 3},
			},
		},
		{
			ip: "10.255.20.22", name: "RD-SW-Acc-4F-B", loc: "北京研发办公区-F4-R1",
			oid:    "1.3.6.1.4.1.25506.1.1021",
			descr:  "H3C Comware Platform Software, Software Version 7.1.070, Release 6326P01 H3C S5130S-28P-EI",
			serial: "219801A1H3CRD000022", stack: 1, cpu: 16, mem: 34, temp: 34,
			chass: "58:66:ba:20:22:00",
			ports: genGEPorts("58:66:ba:20:22", 24, 2, map[int]string{
				1: "QA-Workstation-01", 2: "AP-4F-Lab", 24: "Uplink-4F-A",
			}),
			lldp: []simLLDP{
				{24, "58:66:ba:20:21:00", "GigabitEthernet0/0/24", "RD-SW-Acc-4F-A", "H3C S5130S-28P-EI", "10.255.20.21", 0x20},
				{2, macRDAP2, "eth0", "AP-4F-Lab", "UniFi U6-Pro", "10.255.21.204", 0x10},
			},
			fdb: []simFDB{
				{21, macRDQAPC1, 1}, {23, macRDAP2, 2},
			},
		},
		{
			ip: "10.255.20.31", name: "RD-SW-Acc-5F-A", loc: "北京研发办公区-F5-R1",
			oid:    "1.3.6.1.4.1.4881.1.1.10.1.180",
			descr:  "Ruijie Gigabit Ethernet Switch RG-S2910-24GT4XS-E By Ruijie Networks, RGOS 11.4(1)B70P2",
			serial: "G1RJ5F000031", stack: 1, cpu: 12, mem: 30, temp: 33,
			chass: "00:d0:f8:20:31:00",
			ports: append(
				genGEPorts("00:d0:f8:20:31", 24, 3, map[int]string{
					1: "RD-Print-Srv-01", 2: "IPPhone-5F-BoardRoom", 3: "Cam-5F-Corridor",
				}),
				simPort{idx: 41, name: "XGigabitEthernet0/0/1", ifType: 6, speed: 10000, mac: "00:d0:f8:20:31:41", alias: "Uplink-RD-Agg-01"},
			),
			lldp: []simLLDP{
				{41, "48:0f:cf:20:01:00", "XGigabitEthernet0/0/3", "RD-SW-Agg-01", "Huawei S5735", "10.255.20.1", 0x20},
				{2, macRDConfPh, "Port1", "IPPhone-5F-BoardRoom", "Yealink CP965", "10.255.21.231", 0x04},
			},
			fdb: []simFDB{
				{21, macRDPrintS, 1}, {22, macRDConfPh, 2}, {24, macRDCam2, 3},
			},
		},

		// ==================== Site 3: 上海分支机构 ====================
		{
			ip: "10.255.30.1", name: "SH-FW-Edge-01", loc: "上海分支机构-SH-A01",
			oid:    "1.3.6.1.4.1.2011.2.82.1",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (USG6510E V600R007C20SPC300)",
			serial: "2102352USGSH000001", stack: 1, cpu: 20, mem: 41, temp: 38,
			chass: "48:0f:cf:30:01:00",
			ports: []simPort{
				{idx: 1, name: "GigabitEthernet1/0/1", ifType: 6, speed: 1000, mac: "48:0f:cf:30:01:01", alias: "MPLS-WAN-BeijingHQ"},
				{idx: 2, name: "GigabitEthernet1/0/2", ifType: 6, speed: 1000, mac: "48:0f:cf:30:01:02", alias: "ISP-Shanghai-Telecom"},
				{idx: 12, name: "XGigabitEthernet1/0/2", ifType: 6, speed: 10000, mac: "48:0f:cf:30:01:12", alias: "To-SH-SW-Core-01"},
			},
			lldp: []simLLDP{
				{1, "48:0f:cf:10:06:00", "GigabitEthernet0/0/1", "BJ-RTR-WAN-01", "Huawei NE40E-X3A", "10.255.10.6", 0x08},
				{12, "48:0f:cf:30:02:00", "XGigabitEthernet0/0/1", "SH-SW-Core-01", "Huawei S6730-H24X6C", "10.255.30.2", 0x28},
			},
			arp: shArps,
		},
		{
			ip: "10.255.30.2", name: "SH-SW-Core-01", loc: "上海分支机构-SH-A01",
			oid:    "1.3.6.1.4.1.2011.2.23.620",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (S6730-H24X6C V200R021C00SPC100)",
			serial: "2102353S67SH000002", stack: 1, cpu: 24, mem: 47, temp: 40,
			chass: "48:0f:cf:30:02:00",
			ports: append(
				genGEPorts("48:0f:cf:30:02", 24, 2, map[int]string{
					1: "To-SH-SW-Acc-01", 2: "To-SH-SW-Acc-02",
				}),
				simPort{idx: 41, name: "XGigabitEthernet0/0/1", ifType: 6, speed: 10000, mac: "48:0f:cf:30:02:41", alias: "Uplink-SH-FW-Edge-01"},
				simPort{idx: 42, name: "XGigabitEthernet0/0/2", ifType: 6, speed: 10000, mac: "48:0f:cf:30:02:42", alias: "Fiber-To-SH-A02-Srv"},
			),
			lldp: []simLLDP{
				{41, "48:0f:cf:30:01:00", "XGigabitEthernet1/0/2", "SH-FW-Edge-01", "Huawei USG6510E", "10.255.30.1", 0x08},
				{42, "48:0f:cf:30:13:00", "XGigabitEthernet0/0/1", "SH-SW-Srv-01", "Huawei S5735", "10.255.30.13", 0x20},
				{1, "48:0f:cf:30:11:00", "GigabitEthernet0/0/24", "SH-SW-Acc-01", "Huawei S5720", "10.255.30.11", 0x20},
				{2, "48:0f:cf:30:12:00", "GigabitEthernet0/0/24", "SH-SW-Acc-02", "Huawei S5720", "10.255.30.12", 0x20},
			},
			arp: shArps,
		},
		{
			ip: "10.255.30.11", name: "SH-SW-Acc-01", loc: "上海分支机构-SH-A01",
			oid:    "1.3.6.1.4.1.2011.2.23.380",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (S5720-28P-LI-AC V200R011C10SPC600)",
			serial: "2102354S57SH000011", stack: 1, cpu: 13, mem: 31, temp: 34,
			chass: "48:0f:cf:30:11:00",
			ports: genGEPorts("48:0f:cf:30:11", 24, 3, map[int]string{
				1: "Sales-PC-SH01", 2: "IPPhone-SH-Front", 3: "AP-SH-Sales", 24: "Uplink-SH-Core-01",
			}),
			lldp: []simLLDP{
				{24, "48:0f:cf:30:02:00", "GigabitEthernet0/0/1", "SH-SW-Core-01", "Huawei S6730", "10.255.30.2", 0x20},
				{2, macSHPhone, "Port1", "IPPhone-SH-Front", "Yealink SIP-T46U", "10.255.31.102", 0x04},
				{3, macSHAP1, "eth0", "AP-SH-Sales", "UniFi U6-Pro", "10.255.31.103", 0x10},
			},
			fdb: []simFDB{
				{31, macSHPC1, 1}, {32, macSHPhone, 2}, {33, macSHAP1, 3},
			},
		},
		{
			ip: "10.255.30.12", name: "SH-SW-Acc-02", loc: "上海分支机构-SH-A01",
			oid:    "1.3.6.1.4.1.2011.2.23.380",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (S5720-28P-LI-AC V200R011C10SPC600)",
			serial: "2102354S57SH000012", stack: 1, cpu: 14, mem: 32, temp: 34,
			chass: "48:0f:cf:30:12:00",
			ports: genGEPorts("48:0f:cf:30:12", 24, 3, map[int]string{
				1: "Support-Mac-SH01", 2: "Printer-SH-01", 3: "Cam-SH-Lobby", 24: "Uplink-SH-Core-01",
			}),
			lldp: []simLLDP{
				{24, "48:0f:cf:30:02:00", "GigabitEthernet0/0/2", "SH-SW-Core-01", "Huawei S6730", "10.255.30.2", 0x20},
			},
			fdb: []simFDB{
				{31, macSHPC2, 1}, {31, macSHPrt1, 2}, {34, macSHCam1, 3},
			},
		},
		{
			ip: "10.255.30.13", name: "SH-SW-Srv-01", loc: "上海分支机构-SH-A02",
			oid:    "1.3.6.1.4.1.2011.2.23.600",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (S5735-S24T4X V200R021C00SPC100)",
			serial: "2102353S57SH000013", stack: 1, cpu: 19, mem: 38, temp: 36,
			chass: "48:0f:cf:30:13:00",
			ports: append(
				genGEPorts("48:0f:cf:30:13", 24, 3, map[int]string{
					1: "SH-App-Srv-01", 2: "SH-Cache-01", 3: "SH-AD-DC-01",
				}),
				simPort{idx: 41, name: "XGigabitEthernet0/0/1", ifType: 6, speed: 10000, mac: "48:0f:cf:30:13:41", alias: "Uplink-SH-Core-01"},
			),
			lldp: []simLLDP{
				{41, "48:0f:cf:30:02:00", "XGigabitEthernet0/0/2", "SH-SW-Core-01", "Huawei S6730", "10.255.30.2", 0x20},
			},
			fdb: []simFDB{
				{31, macSHApp, 1}, {31, macSHCache, 2}, {31, macSHAD, 3},
			},
		},

		// ==================== Site 4: 深圳分支机构 ====================
		{
			ip: "10.255.40.1", name: "SZ-FW-Edge-01", loc: "深圳分支机构-SZ-A01",
			oid:    "1.3.6.1.4.1.2011.2.82.1",
			descr:  "Huawei Versatile Routing Platform Software VRP (R) software, Version 5.170 (USG6510E V600R007C20SPC300)",
			serial: "2102352USGSZ000001", stack: 1, cpu: 17, mem: 39, temp: 37,
			chass: "48:0f:cf:40:01:00",
			ports: []simPort{
				{idx: 1, name: "GigabitEthernet1/0/1", ifType: 6, speed: 1000, mac: "48:0f:cf:40:01:01", alias: "MPLS-WAN-BeijingHQ"},
				{idx: 2, name: "GigabitEthernet1/0/2", ifType: 6, speed: 1000, mac: "48:0f:cf:40:01:02", alias: "ISP-Shenzhen-Unicom"},
				{idx: 12, name: "XGigabitEthernet1/0/2", ifType: 6, speed: 10000, mac: "48:0f:cf:40:01:12", alias: "To-SZ-SW-Core-01"},
			},
			lldp: []simLLDP{
				{1, "48:0f:cf:10:06:00", "GigabitEthernet0/0/2", "BJ-RTR-WAN-01", "Huawei NE40E-X3A", "10.255.10.6", 0x08},
				{12, "58:66:ba:40:02:00", "XGigabitEthernet0/0/1", "SZ-SW-Core-01", "H3C S5560X-30C-EI", "10.255.40.2", 0x28},
			},
			arp: szArps,
		},
		{
			ip: "10.255.40.2", name: "SZ-SW-Core-01", loc: "深圳分支机构-SZ-A01",
			oid:    "1.3.6.1.4.1.25506.1.1150",
			descr:  "H3C Comware Platform Software, Software Version 7.1.070, Release 6526P01 H3C S5560X-30C-EI",
			serial: "219801A1H3CSZ000002", stack: 1, cpu: 22, mem: 44, temp: 38,
			chass: "58:66:ba:40:02:00",
			ports: append(
				genGEPorts("58:66:ba:40:02", 24, 1, map[int]string{
					1: "To-SZ-SW-Acc-01",
				}),
				simPort{idx: 41, name: "XGigabitEthernet0/0/1", ifType: 6, speed: 10000, mac: "58:66:ba:40:02:41", alias: "Uplink-SZ-FW-Edge-01"},
				simPort{idx: 42, name: "XGigabitEthernet0/0/2", ifType: 6, speed: 10000, mac: "58:66:ba:40:02:42", alias: "Fiber-To-SZ-A02"},
			),
			lldp: []simLLDP{
				{41, "48:0f:cf:40:01:00", "XGigabitEthernet1/0/2", "SZ-FW-Edge-01", "Huawei USG6510E", "10.255.40.1", 0x08},
				{42, "00:d0:f8:40:12:00", "XGigabitEthernet0/0/1", "SZ-SW-Acc-02", "Ruijie RG-S2910-24GT4XS-E", "10.255.40.12", 0x20},
				{1, "58:66:ba:40:11:00", "GigabitEthernet0/0/24", "SZ-SW-Acc-01", "H3C S5130S-28P-EI", "10.255.40.11", 0x20},
			},
			arp: szArps,
		},
		{
			ip: "10.255.40.11", name: "SZ-SW-Acc-01", loc: "深圳分支机构-SZ-A01",
			oid:    "1.3.6.1.4.1.25506.1.1021",
			descr:  "H3C Comware Platform Software, Software Version 7.1.070, Release 6326P01 H3C S5130S-28P-EI",
			serial: "219801A1H3CSZ000011", stack: 1, cpu: 15, mem: 34, temp: 35,
			chass: "58:66:ba:40:11:00",
			ports: genGEPorts("58:66:ba:40:11", 24, 3, map[int]string{
				1: "SZ-Office-PC01", 2: "AP-SZ-Office", 3: "IPPhone-SZ-01", 24: "Uplink-SZ-Core-01",
			}),
			lldp: []simLLDP{
				{24, "58:66:ba:40:02:00", "GigabitEthernet0/0/1", "SZ-SW-Core-01", "H3C S5560X-30C-EI", "10.255.40.2", 0x20},
				{2, macSZAP1, "eth0", "AP-SZ-Office", "UniFi U6-Pro", "10.255.41.102", 0x10},
				{3, macSZPhone, "Port1", "IPPhone-SZ-01", "Yealink SIP-T46U", "10.255.41.103", 0x04},
			},
			fdb: []simFDB{
				{41, macSZPC1, 1}, {43, macSZAP1, 2}, {42, macSZPhone, 3},
			},
		},
		{
			ip: "10.255.40.12", name: "SZ-SW-Acc-02", loc: "深圳分支机构-SZ-A02",
			oid:    "1.3.6.1.4.1.4881.1.1.10.1.180",
			descr:  "Ruijie Gigabit Ethernet Switch RG-S2910-24GT4XS-E By Ruijie Networks, RGOS 11.4(1)B70P2",
			serial: "G1RJSZ000012", stack: 1, cpu: 16, mem: 35, temp: 36,
			chass: "00:d0:f8:40:12:00",
			ports: append(
				genGEPorts("00:d0:f8:40:12", 24, 3, map[int]string{
					1: "SZ-Edge-Srv-01", 2: "SZ-IoT-GW-01", 3: "Cam-SZ-Lab",
				}),
				simPort{idx: 41, name: "XGigabitEthernet0/0/1", ifType: 6, speed: 10000, mac: "00:d0:f8:40:12:41", alias: "Uplink-SZ-Core-01"},
			),
			lldp: []simLLDP{
				{41, "58:66:ba:40:02:00", "XGigabitEthernet0/0/2", "SZ-SW-Core-01", "H3C S5560X-30C-EI", "10.255.40.2", 0x20},
			},
			fdb: []simFDB{
				{41, macSZEdge, 1}, {41, macSZIoT, 2}, {44, macSZCam1, 3},
			},
		},
	}

	out := make(map[string]map[string]snmpx.PDU, len(devs))
	for _, d := range devs {
		out[d.ip] = encodeDevice(d)
	}
	return out
}
