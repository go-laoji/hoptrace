package snmpx

// 标准 MIB OID 常量(均不带前导点)。厂商私有 OID 各自维护在 driver_<vendor>.go 中。
const (
	// SNMPv2-MIB
	oidSysDescr    = "1.3.6.1.2.1.1.1.0"
	oidSysObjectID = "1.3.6.1.2.1.1.2.0"
	oidSysUpTime   = "1.3.6.1.2.1.1.3.0"
	oidSysName     = "1.3.6.1.2.1.1.5.0"
	oidSysLocation = "1.3.6.1.2.1.1.6.0"

	// IF-MIB
	oidIfDescr       = "1.3.6.1.2.1.2.2.1.2"
	oidIfType        = "1.3.6.1.2.1.2.2.1.3"
	oidIfSpeed       = "1.3.6.1.2.1.2.2.1.5"
	oidIfPhysAddress = "1.3.6.1.2.1.2.2.1.6"
	oidIfAdminStatus = "1.3.6.1.2.1.2.2.1.7"
	oidIfOperStatus  = "1.3.6.1.2.1.2.2.1.8"
	oidIfInOctets    = "1.3.6.1.2.1.2.2.1.10"
	oidIfInErrors    = "1.3.6.1.2.1.2.2.1.14"
	oidIfOutOctets   = "1.3.6.1.2.1.2.2.1.16"
	oidIfOutErrors   = "1.3.6.1.2.1.2.2.1.20"
	oidIfName        = "1.3.6.1.2.1.31.1.1.1.1"
	oidIfHCInOctets  = "1.3.6.1.2.1.31.1.1.1.6"
	oidIfHCOutOctets = "1.3.6.1.2.1.31.1.1.1.10"
	oidIfHighSpeed   = "1.3.6.1.2.1.31.1.1.1.15"
	oidIfAlias       = "1.3.6.1.2.1.31.1.1.1.18"

	// IP-MIB (本机管理/业务 IP)
	oidIPAdEntAddr = "1.3.6.1.2.1.4.20.1.1"

	// ARP: 优先 IP-MIB ipNetToPhysicalPhysAddress, 兜底 RFC1213 ipNetToMediaPhysAddress
	oidIPNetToPhysicalPhys = "1.3.6.1.2.1.4.35.1.4"
	oidIPNetToMediaPhys    = "1.3.6.1.2.1.4.22.1.2"

	// IEEE8023-LAG-MIB: dot3adAggPortAttachedAggID (成员口 ifIndex -> 聚合口 ifIndex)
	oidDot3adAggPortAttached = "1.2.840.10006.300.43.1.2.1.1.13"

	// BRIDGE-MIB & Q-BRIDGE-MIB
	oidDot1dBaseBridgeAddr  = "1.3.6.1.2.1.17.1.1.0"
	oidDot1dBasePortIfIndex = "1.3.6.1.2.1.17.1.4.1.2"
	oidDot1dStpPortState    = "1.3.6.1.2.1.17.2.15.1.3"
	oidDot1dTpFdbPort       = "1.3.6.1.2.1.17.4.3.1.2"
	oidDot1dTpFdbStatus     = "1.3.6.1.2.1.17.4.3.1.3"
	oidDot1qTpFdbPort       = "1.3.6.1.2.1.17.7.1.2.2.1.2"
	oidDot1qTpFdbStatus     = "1.3.6.1.2.1.17.7.1.2.2.1.3"
	oidDot1qPvid            = "1.3.6.1.2.1.17.7.1.4.5.1.1" // dot1dBasePort -> PVID

	// POWER-ETHERNET-MIB (RFC 3621 标准 PoE 预算与端口状态)
	oidPethPsePortAdminEnable     = "1.3.6.1.2.1.105.1.1.1.3"
	oidPethPsePortDetectionStatus = "1.3.6.1.2.1.105.1.1.1.6"
	oidPethMainPsePower           = "1.3.6.1.2.1.105.1.3.1.1.2" // 整机预算(W)
	oidPethMainPseConsumption     = "1.3.6.1.2.1.105.1.3.1.1.4" // 整机已用(W)

	// VRRP-MIB (RFC 2787 标准虚拟路由冗余状态)
	oidVrrpOperState     = "1.3.6.1.2.1.68.1.3.1.3"
	oidVrrpOperPriority  = "1.3.6.1.2.1.68.1.3.1.5"
	oidVrrpOperPrimaryIP = "1.3.6.1.2.1.68.1.3.1.7"

	// IP-FORWARD-MIB / RFC1213 ipRouteTable (标准三层路由表)
	oidIpRouteDest    = "1.3.6.1.2.1.4.21.1.1"
	oidIpRouteIfIndex = "1.3.6.1.2.1.4.21.1.2"
	oidIpRouteMetric1 = "1.3.6.1.2.1.4.21.1.3"
	oidIpRouteNextHop = "1.3.6.1.2.1.4.21.1.7"
	oidIpRouteProto   = "1.3.6.1.2.1.4.21.1.9"
	oidIpRouteMask    = "1.3.6.1.2.1.4.21.1.11"

	// LLDP-MIB (IEEE 802.1AB)
	oidLldpLocChassisID    = "1.0.8802.1.1.2.1.3.2.0"
	oidLldpLocPortID       = "1.0.8802.1.1.2.1.3.7.1.3"
	oidLldpLocPortDesc     = "1.0.8802.1.1.2.1.3.7.1.4"
	oidLldpRemChassisSub   = "1.0.8802.1.1.2.1.4.1.1.4"
	oidLldpRemChassisID    = "1.0.8802.1.1.2.1.4.1.1.5"
	oidLldpRemPortSub      = "1.0.8802.1.1.2.1.4.1.1.6"
	oidLldpRemPortID       = "1.0.8802.1.1.2.1.4.1.1.7"
	oidLldpRemPortDesc     = "1.0.8802.1.1.2.1.4.1.1.8"
	oidLldpRemSysName      = "1.0.8802.1.1.2.1.4.1.1.9"
	oidLldpRemSysDesc      = "1.0.8802.1.1.2.1.4.1.1.10"
	oidLldpRemSysCapEn     = "1.0.8802.1.1.2.1.4.1.1.12"
	oidLldpRemManAddrIfSub = "1.0.8802.1.1.2.1.4.2.1.3"

	// ENTITY-MIB (物理实体: 堆叠成员数 / 序列号 / 型号 / 软件版本)
	oidEntPhysicalClass       = "1.3.6.1.2.1.47.1.1.1.1.5"
	oidEntPhysicalSoftwareRev = "1.3.6.1.2.1.47.1.1.1.1.10"
	oidEntPhysicalSerialNum   = "1.3.6.1.2.1.47.1.1.1.1.11"
	oidEntPhysicalModelName   = "1.3.6.1.2.1.47.1.1.1.1.13"

	// ENTITY-SENSOR-MIB (标准温度传感器)
	oidEntPhySensorType      = "1.3.6.1.2.1.99.1.1.1.1"
	oidEntPhySensorPrecision = "1.3.6.1.2.1.99.1.1.1.3"
	oidEntPhySensorValue     = "1.3.6.1.2.1.99.1.1.1.4"

	// HOST-RESOURCES-MIB (通用 CPU / 内存兜底)
	oidHrStorageType  = "1.3.6.1.2.1.25.2.3.1.2"
	oidHrStorageDescr = "1.3.6.1.2.1.25.2.3.1.3"
	oidHrStorageSize  = "1.3.6.1.2.1.25.2.3.1.5"
	oidHrStorageUsed  = "1.3.6.1.2.1.25.2.3.1.6"
	oidHrStorageRam   = "1.3.6.1.2.1.25.2.1.2"
	oidHrProcessorLd  = "1.3.6.1.2.1.25.3.3.1.2"

	// UCD-SNMP-MIB (Linux/OpenWrt/SMB 网关常用 CPU / 内存兜底)
	oidUcdMemTotalReal = "1.3.6.1.4.1.2021.4.5.0"
	oidUcdMemAvailReal = "1.3.6.1.4.1.2021.4.6.0"
	oidUcdMemBuffer    = "1.3.6.1.4.1.2021.4.14.0"
	oidUcdMemCached    = "1.3.6.1.4.1.2021.4.15.0"
	oidUcdSSCpuIdle    = "1.3.6.1.4.1.2021.11.11.0"
)
