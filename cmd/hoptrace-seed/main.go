package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"hoptrace/internal/biz"
	"hoptrace/internal/conf"
	"hoptrace/internal/data"
	"hoptrace/internal/data/snmpx"
	"hoptrace/internal/data/snmpx/sim"
)

func main() {
	dbPath := flag.String("db", "data/hoptrace.db", "SQLite database path")
	secretKey := flag.String("secret", "hoptrace-dev-secret-change-me", "security.secret_key (must match configs/config.yaml)")
	reset := flag.Bool("reset", true, "remove existing sqlite db before seeding")
	flag.Parse()

	if *reset {
		for _, suffix := range []string{"", "-wal", "-shm"} {
			_ = os.Remove(*dbPath + suffix)
		}
		if dir := filepath.Dir(*dbPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				fatalf("mkdir %s: %v", dir, err)
			}
		}
	}

	ctx := context.Background()
	d, cleanup, err := data.NewData(
		&conf.Data{Database: &conf.Data_Database{Driver: "sqlite", Source: *dbPath, AutoMigrate: true}},
		&conf.Security{SecretKey: *secretKey},
	)
	if err != nil {
		fatalf("NewData: %v", err)
	}
	defer cleanup()

	credRepo := data.NewCredentialRepo(d)
	devRepo := data.NewDeviceRepo(d)
	topoRepo := data.NewTopologyRepo(d)
	epRepo := data.NewEndpointRepo(d)
	jobRepo := data.NewJobRepo(d)
	siteRepo := data.NewSiteRepo(d)
	rackRepo := data.NewRackRepo(d)
	alertRepo := data.NewAlertRepo(d)
	backupRepo := data.NewBackupRepo(d)

	collector := snmpx.NewCollector(sim.NewDialer())
	opts := biz.Options{Concurrency: 10, SuspectMACThreshold: 30, OfflineMissRounds: 2, MoveConfirmRounds: 2}
	bus := biz.NewEventBus()
	alertUC := biz.NewAlertUsecase(alertRepo, data.NewAlertNotifier(), bus)
	topoUC := biz.NewTopologyUsecase(devRepo, topoRepo, epRepo, nil, opts)
	epUC := biz.NewEndpointUsecase(epRepo, devRepo, alertUC, opts)
	pollUC := biz.NewPollUsecase(devRepo, credRepo, collector, topoUC, epUC, alertUC, bus, opts)
	credUC := biz.NewCredentialUsecase(credRepo)
	discUC := biz.NewDiscoveryUsecase(jobRepo, devRepo, credRepo, collector, pollUC)
	siteUC := biz.NewSiteUsecase(siteRepo)
	rackUC := biz.NewRackUsecase(rackRepo, devRepo, epRepo, siteRepo)
	backupUC := biz.NewBackupUsecase(backupRepo, devRepo, data.NewControlRepo(d), data.NewConfigFetcher(&conf.Collector{Simulate: true}))

	// 1. 创建 SNMP 凭据
	cred, err := credUC.Save(ctx, &biz.Credential{
		Name:      "enterprise-sim-v2c",
		Version:   "v2c",
		Community: "public",
		Port:      161,
	})
	if err != nil {
		fatalf("save credential: %v", err)
	}

	// 2. 通过真实发现引擎从北京边界防火墙出发，沿 LLDP 自动发现全部 4 个站点 29 台设备
	fmt.Println("==> Running simulated LLDP discovery from 10.255.10.1 ...")
	job, err := discUC.Start(ctx, biz.DiscoveryRequest{
		Seeds:           []string{"10.255.10.1"},
		CredentialIDs:   []uint{cred.ID},
		ExpandNeighbors: true,
		Site:            "北京总部核心机房",
	})
	if err != nil {
		fatalf("start discovery: %v", err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		j, err := discUC.Get(ctx, job.ID)
		if err != nil {
			fatalf("get job: %v", err)
		}
		if j.Status == biz.JobDone {
			fmt.Printf("    Discovery done: probed=%d found=%d\n", j.Probed, j.Found)
			break
		}
		if j.Status == biz.JobFailed {
			fatalf("discovery failed: %s", j.Log)
		}
		time.Sleep(100 * time.Millisecond)
	}

	// 3. 创建 4 个站点（机房 / 办公区 / 分支机构）
	siteDefs := []*biz.Site{
		{
			Name:        "北京总部核心机房",
			Code:        "BJ-HQ-DC",
			Type:        biz.SiteTypeDatacenter,
			Address:     "北京市海淀区中关村软件园二期 A 座 B1 层核心机房",
			Contact:     "张明 (138-0010-8801)",
			CIDRs:       []string{"10.255.10.0/24", "10.255.50.0/24"},
			Description: "集团主数据中心，部署双活核心交换机、双机热备出口防火墙、K8S 集群、存储阵列与 AI 算力节点",
		},
		{
			Name:        "北京研发办公区",
			Code:        "BJ-RD-OFF",
			Type:        biz.SiteTypeOffice,
			Address:     "北京市海淀区中关村软件园二期 A 座 3F-5F",
			Contact:     "李婷 (138-0010-8802)",
			CIDRs:       []string{"10.255.20.0/24", "10.255.21.0/24"},
			Description: "研发、测试与行政办公区，3-5 层弱电间万兆光纤汇聚至总部核心",
		},
		{
			Name:        "上海分支机构",
			Code:        "SH-BR",
			Type:        biz.SiteTypeBranch,
			Address:     "上海市浦东新区张江高科技园区科苑路 88 号 12F",
			Contact:     "王磊 (139-0021-6601)",
			CIDRs:       []string{"10.255.30.0/24", "10.255.31.0/24"},
			Description: "华东区销售与技术支持中心，通过 MPLS 专线与北京总部互联",
		},
		{
			Name:        "深圳分支机构",
			Code:        "SZ-BR",
			Type:        biz.SiteTypeBranch,
			Address:     "深圳市南山区科技园南区高新南一道 9 号 8F",
			Contact:     "陈浩 (139-0755-7701)",
			CIDRs:       []string{"10.255.40.0/24", "10.255.41.0/24"},
			Description: "华南区研发与边缘计算分支，通过 MPLS 专线与北京总部互联",
		},
	}

	siteByCode := map[string]*biz.Site{}
	for _, s := range siteDefs {
		created, err := siteUC.Create(ctx, s)
		if err != nil {
			fatalf("create site %s: %v", s.Name, err)
		}
		siteByCode[created.Code] = created
	}

	// 4. 创建 13 个机柜（北京核心机房 2排×3列=6柜，研发办公区 3柜，上海 2柜，深圳 2柜）
	type rackDef struct {
		siteCode    string
		name        string
		code        string
		row, col    int
		uHeight     int
		maxPowerW   int
		status      string
		description string
	}
	rackDefs := []rackDef{
		// 北京总部核心机房: A排(Row 1) & B排(Row 2) 面对面冷通道布局
		{"BJ-HQ-DC", "核心网络与边界柜", "A01", 1, 1, 42, 8000, biz.RackStatusNormal, "双核心 CE12804、双出口防火墙、无线 AC 与广域网出口路由器"},
		{"BJ-HQ-DC", "容器与数据库业务柜", "A02", 1, 2, 42, 10000, biz.RackStatusNormal, "K8S 生产集群与主从数据库服务器，40G 双上联核心"},
		{"BJ-HQ-DC", "存储与虚拟化高密柜", "A03", 1, 3, 42, 12000, biz.RackStatusWarning, "全闪存储阵列与 ESXi 宿主机（高负载告警演示）"},
		{"BJ-HQ-DC", "运维平台与基础服务柜", "B01", 2, 1, 42, 8000, biz.RackStatusNormal, "GitLab CI、Prometheus 监控、堡垒机与 DNS/DHCP"},
		{"BJ-HQ-DC", "AI 算力与大数据柜", "B02", 2, 2, 42, 15000, biz.RackStatusNormal, "4U GPU 训练节点、ClickHouse 与 Kafka 集群"},
		{"BJ-HQ-DC", "DMZ 互联网接入柜", "B03", 2, 3, 42, 8000, biz.RackStatusNormal, "DMZ 防火墙、Cisco 接入交换机与对外 Web/API 网关"},

		// 北京研发办公区: 3F / 4F / 5F 弱电间机柜
		{"BJ-RD-OFF", "3层弱电间汇聚柜", "F3-R1", 1, 1, 24, 4000, biz.RackStatusNormal, "办公区汇聚交换机、3层东西区接入与本地构建机"},
		{"BJ-RD-OFF", "4层研发弱电间", "F4-R1", 1, 2, 24, 4000, biz.RackStatusNormal, "4层研发/测试接入交换机与测试环境宿主机"},
		{"BJ-RD-OFF", "5层行政会议弱电间", "F5-R1", 1, 3, 24, 3000, biz.RackStatusNormal, "5层办公接入交换机与打印/会议中控服务器"},

		// 上海分支机构
		{"SH-BR", "上海核心网络柜", "SH-A01", 1, 1, 42, 6000, biz.RackStatusNormal, "上海分支出口防火墙、核心与办公接入交换机"},
		{"SH-BR", "上海业务服务器柜", "SH-A02", 1, 2, 42, 8000, biz.RackStatusNormal, "华东本地应用、缓存与域控服务器"},

		// 深圳分支机构
		{"SZ-BR", "深圳核心网络柜", "SZ-A01", 1, 1, 24, 5000, biz.RackStatusNormal, "华南出口防火墙、核心与办公接入交换机"},
		{"SZ-BR", "深圳边缘计算柜", "SZ-A02", 1, 2, 24, 6000, biz.RackStatusNormal, "实验室交换机、边缘应用与物联网网关服务器"},
	}

	rackByCode := map[string]*biz.Rack{}
	for _, rd := range rackDefs {
		rk, err := rackUC.Create(ctx, &biz.Rack{
			SiteID:      siteByCode[rd.siteCode].ID,
			Name:        rd.name,
			Code:        rd.code,
			Row:         rd.row,
			Col:         rd.col,
			UHeight:     rd.uHeight,
			WidthMm:     600,
			DepthMm:     1000,
			MaxPowerW:   rd.maxPowerW,
			Status:      rd.status,
			Description: rd.description,
		})
		if err != nil {
			fatalf("create rack %s: %v", rd.code, err)
		}
		rackByCode[rk.Code] = rk
	}

	// 5. 为所有设备分配站点、角色、背板板卡布局并上架到指定机柜与 U 位
	allDevs, err := devRepo.ListAll(ctx)
	if err != nil {
		fatalf("list devices: %v", err)
	}
	devByIP := map[string]*biz.Device{}
	for _, dv := range allDevs {
		devByIP[dv.MgmtIP] = dv
	}

	board24GE4XGE := []biz.DeviceBoard{{
		Slot: 0, Subslot: 0, Name: "24G电 + 4×10G光",
		Prefix: "GigabitEthernet", PortCount: 24, StartPort: 1,
		UplinkPrefix: "XGigabitEthernet", UplinkCount: 4, UplinkStart: 1,
	}}
	board24GE2x40GE := []biz.DeviceBoard{{
		Slot: 0, Subslot: 0, Name: "24G电 + 2×40G QSFP",
		Prefix: "GigabitEthernet", PortCount: 24, StartPort: 1,
		UplinkPrefix: "40GE", UplinkCount: 2, UplinkStart: 1,
	}}
	board24GE := []biz.DeviceBoard{{
		Slot: 0, Subslot: 0, Name: "24口千兆电口板",
		Prefix: "GigabitEthernet", PortCount: 24, StartPort: 1,
	}}
	boardCoreChassis := []biz.DeviceBoard{
		{Slot: 1, Subslot: 0, Name: "LPU-1 万兆业务板", Prefix: "XGigabitEthernet", PortCount: 8, StartPort: 1},
		{Slot: 2, Subslot: 0, Name: "LPU-2 万兆汇聚板", Prefix: "XGigabitEthernet", PortCount: 8, StartPort: 1},
		{Slot: 3, Subslot: 0, Name: "LPU-3 40G 核心互联板", Prefix: "40GE", PortCount: 4, StartPort: 1},
	}
	boardFirewall := []biz.DeviceBoard{{
		Slot: 1, Subslot: 0, Name: "4G电 + 2×10G光",
		Prefix: "GigabitEthernet", PortCount: 4, StartPort: 1,
		UplinkPrefix: "XGigabitEthernet", UplinkCount: 2, UplinkStart: 1,
	}}
	boardRouter := []biz.DeviceBoard{{
		Slot: 0, Subslot: 0, Name: "WAN 2G电 + 4×10G光",
		Prefix: "GigabitEthernet", PortCount: 2, StartPort: 1,
		UplinkPrefix: "XGigabitEthernet", UplinkCount: 4, UplinkStart: 1,
	}}
	boardAC := []biz.DeviceBoard{{
		Slot: 0, Subslot: 0, Name: "AC 业务板",
		Prefix: "GigabitEthernet", PortCount: 2, StartPort: 1,
		UplinkPrefix: "XGigabitEthernet", UplinkCount: 2, UplinkStart: 1,
	}}

	type devPlan struct {
		ip       string
		siteCode string
		role     string
		rackCode string
		uStart   int
		uHeight  int
		boards   []biz.DeviceBoard
	}
	devPlans := []devPlan{
		// 北京总部核心机房 - A01
		{"10.255.10.1", "BJ-HQ-DC", biz.RoleFirewall, "A01", 38, 2, boardFirewall},
		{"10.255.10.2", "BJ-HQ-DC", biz.RoleFirewall, "A01", 35, 2, boardFirewall},
		{"10.255.10.3", "BJ-HQ-DC", biz.RoleCore, "A01", 28, 4, boardCoreChassis},
		{"10.255.10.4", "BJ-HQ-DC", biz.RoleCore, "A01", 21, 4, boardCoreChassis},
		{"10.255.10.5", "BJ-HQ-DC", biz.RoleAC, "A01", 16, 2, boardAC},
		{"10.255.10.6", "BJ-HQ-DC", biz.RoleRouter, "A01", 11, 2, boardRouter},
		// A02
		{"10.255.10.11", "BJ-HQ-DC", biz.RoleAggregation, "A02", 40, 1, board24GE2x40GE},
		{"10.255.10.12", "BJ-HQ-DC", biz.RoleAccess, "A02", 38, 1, board24GE},
		// A03
		{"10.255.10.13", "BJ-HQ-DC", biz.RoleAggregation, "A03", 40, 1, board24GE2x40GE},
		// B01
		{"10.255.10.21", "BJ-HQ-DC", biz.RoleAggregation, "B01", 40, 1, board24GE4XGE},
		{"10.255.10.22", "BJ-HQ-DC", biz.RoleAccess, "B01", 37, 1, board24GE},
		// B02
		{"10.255.10.23", "BJ-HQ-DC", biz.RoleAggregation, "B02", 40, 1, board24GE2x40GE},
		// B03
		{"10.255.10.24", "BJ-HQ-DC", biz.RoleFirewall, "B03", 40, 1, boardFirewall},
		{"10.255.10.25", "BJ-HQ-DC", biz.RoleAccess, "B03", 38, 1, board24GE},

		// 北京研发办公区
		{"10.255.20.1", "BJ-RD-OFF", biz.RoleAggregation, "F3-R1", 21, 2, board24GE4XGE},
		{"10.255.20.11", "BJ-RD-OFF", biz.RoleAccess, "F3-R1", 18, 1, board24GE},
		{"10.255.20.12", "BJ-RD-OFF", biz.RoleAccess, "F3-R1", 16, 1, board24GE},
		{"10.255.20.21", "BJ-RD-OFF", biz.RoleAccess, "F4-R1", 21, 1, board24GE4XGE},
		{"10.255.20.22", "BJ-RD-OFF", biz.RoleAccess, "F4-R1", 18, 1, board24GE},
		{"10.255.20.31", "BJ-RD-OFF", biz.RoleAccess, "F5-R1", 21, 1, board24GE4XGE},

		// 上海分支机构
		{"10.255.30.1", "SH-BR", biz.RoleFirewall, "SH-A01", 38, 1, boardFirewall},
		{"10.255.30.2", "SH-BR", biz.RoleCore, "SH-A01", 34, 2, board24GE4XGE},
		{"10.255.30.11", "SH-BR", biz.RoleAccess, "SH-A01", 30, 1, board24GE},
		{"10.255.30.12", "SH-BR", biz.RoleAccess, "SH-A01", 28, 1, board24GE},
		{"10.255.30.13", "SH-BR", biz.RoleAccess, "SH-A02", 38, 1, board24GE4XGE},

		// 深圳分支机构
		{"10.255.40.1", "SZ-BR", biz.RoleFirewall, "SZ-A01", 21, 1, boardFirewall},
		{"10.255.40.2", "SZ-BR", biz.RoleCore, "SZ-A01", 18, 1, board24GE4XGE},
		{"10.255.40.11", "SZ-BR", biz.RoleAccess, "SZ-A01", 15, 1, board24GE},
		{"10.255.40.12", "SZ-BR", biz.RoleAccess, "SZ-A02", 20, 1, board24GE4XGE},
	}

	for _, p := range devPlans {
		dv, ok := devByIP[p.ip]
		if !ok {
			fatalf("device %s not discovered", p.ip)
		}
		dv.Site = siteByCode[p.siteCode].Name
		dv.Role = p.role
		dv.RoleManual = true
		dv.Boards = p.boards
		if err := devRepo.Update(ctx, dv); err != nil {
			fatalf("update device %s: %v", dv.Name, err)
		}
		rk := rackByCode[p.rackCode]
		if _, err := rackUC.MountDevice(ctx, rk.ID, dv.ID, p.uStart, p.uHeight, biz.RackSideFront); err != nil {
			fatalf("mount device %s into %s U%d: %v", dv.Name, p.rackCode, p.uStart, err)
		}
	}

	// 6. 完善终端名称/负责人/类型，并将所有机房服务器挂载到对应机柜与 U 位（生成绿色 Cat6 服务器跳线）
	eps, _, err := epUC.List(ctx, biz.EndpointFilter{}, 1, 500)
	if err != nil {
		fatalf("list endpoints: %v", err)
	}
	epByIP := map[string]*biz.Endpoint{}
	for _, e := range eps {
		epByIP[e.IP] = e
	}

	type epPlan struct {
		ip       string
		name     string
		typ      string
		owner    string
		tags     []string
		rackCode string // 非空则上架到机柜
		uStart   int
		uHeight  int
	}
	epPlans := []epPlan{
		// 北京核心机房 A02 服务器
		{"10.255.50.11", "K8S-Master-01", biz.TypeServer, "基础架构组", []string{"k8s", "prod"}, "A02", 29, 2},
		{"10.255.50.12", "K8S-Master-02", biz.TypeServer, "基础架构组", []string{"k8s", "prod"}, "A02", 26, 2},
		{"10.255.50.13", "K8S-Worker-01", biz.TypeServer, "基础架构组", []string{"k8s", "prod"}, "A02", 23, 2},
		{"10.255.50.14", "K8S-Worker-02", biz.TypeServer, "基础架构组", []string{"k8s", "prod"}, "A02", 20, 2},
		{"10.255.50.21", "DB-Primary-01", biz.TypeServer, "DBA团队", []string{"postgres", "core"}, "A02", 15, 2},
		{"10.255.50.22", "DB-Replica-01", biz.TypeServer, "DBA团队", []string{"postgres", "core"}, "A02", 12, 2},
		// 北京核心机房 A03 存储与虚拟化
		{"10.255.50.31", "SAN-Storage-01", biz.TypeServer, "存储团队", []string{"storage", "san"}, "A03", 33, 4},
		{"10.255.50.32", "SAN-Storage-02", biz.TypeServer, "存储团队", []string{"storage", "san"}, "A03", 27, 4},
		{"10.255.50.41", "VMware-ESXi-01", biz.TypeServer, "虚拟化团队", []string{"esxi", "prod"}, "A03", 22, 2},
		{"10.255.50.42", "VMware-ESXi-02", biz.TypeServer, "虚拟化团队", []string{"esxi", "prod"}, "A03", 19, 2},
		{"10.255.50.45", "Backup-NAS-01", biz.TypeServer, "存储团队", []string{"backup"}, "A03", 14, 2},
		// 北京核心机房 B01 运维平台
		{"10.255.50.51", "GitLab-CI-01", biz.TypeServer, "DevOps组", []string{"ci", "git"}, "B01", 28, 2},
		{"10.255.50.52", "Monitor-Prom-01", biz.TypeServer, "SRE团队", []string{"monitor"}, "B01", 24, 2},
		{"10.255.50.53", "JumpServer-01", biz.TypeServer, "安全团队", []string{"bastion"}, "B01", 20, 1},
		{"10.255.50.54", "DNS-DHCP-01", biz.TypeServer, "网络团队", []string{"infra"}, "B01", 17, 1},
		// 北京核心机房 B02 AI算力与大数据
		{"10.255.50.61", "GPU-Node-01", biz.TypeServer, "AI算法组", []string{"gpu", "a100"}, "B02", 30, 4},
		{"10.255.50.62", "GPU-Node-02", biz.TypeServer, "AI算法组", []string{"gpu", "a100"}, "B02", 24, 4},
		{"10.255.50.63", "ClickHouse-01", biz.TypeServer, "数据平台组", []string{"olap"}, "B02", 18, 2},
		{"10.255.50.64", "Kafka-Broker-01", biz.TypeServer, "数据平台组", []string{"mq"}, "B02", 14, 2},
		// 北京核心机房 B03 DMZ
		{"10.255.50.71", "Web-Gateway-01", biz.TypeServer, "网关组", []string{"dmz", "nginx"}, "B03", 28, 1},
		{"10.255.50.72", "Web-Gateway-02", biz.TypeServer, "网关组", []string{"dmz", "nginx"}, "B03", 25, 1},
		{"10.255.50.73", "API-Prod-01", biz.TypeServer, "后端研发", []string{"dmz", "api"}, "B03", 20, 2},

		// 北京研发办公区 (服务器 + 办公终端)
		{"10.255.21.11", "RD-Build-Srv-01", biz.TypeServer, "构建团队", []string{"build"}, "F3-R1", 10, 2},
		{"10.255.21.21", "RD-Test-Env-01", biz.TypeServer, "测试团队", []string{"qa"}, "F4-R1", 12, 2},
		{"10.255.21.31", "RD-Print-Srv-01", biz.TypeServer, "IT支持", []string{"office"}, "F5-R1", 15, 1},
		{"10.255.21.101", "Workstation-3F-01", biz.TypePC, "赵刚", []string{"3F"}, "", 0, 0},
		{"10.255.21.102", "MacBook-3F-02", biz.TypePC, "周敏", []string{"3F"}, "", 0, 0},
		{"10.255.21.103", "IPPhone-3F-Reception", biz.TypePhone, "前台", []string{"voip"}, "", 0, 0},
		{"10.255.21.104", "AP-3F-Hall", biz.TypeAP, "网络团队", []string{"wifi"}, "", 0, 0},
		{"10.255.21.105", "Printer-3F-East", biz.TypePrinter, "行政部", []string{"printer"}, "", 0, 0},
		{"10.255.21.106", "Cam-3F-Gate", biz.TypeCamera, "安防部", []string{"cctv"}, "", 0, 0},
		{"10.255.21.201", "MacBook-Arch-01", biz.TypePC, "架构师A", []string{"4F"}, "", 0, 0},
		{"10.255.21.202", "MacBook-Dev-02", biz.TypePC, "研发B", []string{"4F"}, "", 0, 0},
		{"10.255.21.203", "QA-Workstation-01", biz.TypePC, "测试C", []string{"4F"}, "", 0, 0},
		{"10.255.21.204", "AP-4F-Lab", biz.TypeAP, "网络团队", []string{"wifi"}, "", 0, 0},
		{"10.255.21.231", "IPPhone-5F-BoardRoom", biz.TypePhone, "行政部", []string{"voip"}, "", 0, 0},
		{"10.255.21.232", "Cam-5F-Corridor", biz.TypeCamera, "安防部", []string{"cctv"}, "", 0, 0},

		// 上海分支机构
		{"10.255.31.11", "SH-App-Srv-01", biz.TypeServer, "华东运维", []string{"sh", "prod"}, "SH-A02", 26, 2},
		{"10.255.31.12", "SH-Cache-01", biz.TypeServer, "华东运维", []string{"sh", "redis"}, "SH-A02", 22, 2},
		{"10.255.31.13", "SH-AD-DC-01", biz.TypeServer, "华东IT", []string{"sh", "ad"}, "SH-A02", 18, 1},
		{"10.255.31.101", "Sales-PC-SH01", biz.TypePC, "林雪", []string{"sales"}, "", 0, 0},
		{"10.255.31.102", "IPPhone-SH-Front", biz.TypePhone, "上海前台", []string{"voip"}, "", 0, 0},
		{"10.255.31.103", "AP-SH-Sales", biz.TypeAP, "华东IT", []string{"wifi"}, "", 0, 0},
		{"10.255.31.104", "Support-Mac-SH01", biz.TypePC, "孙强", []string{"support"}, "", 0, 0},
		{"10.255.31.105", "Printer-SH-01", biz.TypePrinter, "上海行政", []string{"printer"}, "", 0, 0},
		{"10.255.31.106", "Cam-SH-Lobby", biz.TypeCamera, "上海安防", []string{"cctv"}, "", 0, 0},

		// 深圳分支机构
		{"10.255.41.11", "SZ-Edge-Srv-01", biz.TypeServer, "华南运维", []string{"sz", "edge"}, "SZ-A02", 14, 2},
		{"10.255.41.12", "SZ-IoT-GW-01", biz.TypeServer, "物联网组", []string{"sz", "iot"}, "SZ-A02", 10, 2},
		{"10.255.41.101", "SZ-Office-PC01", biz.TypePC, "吴涛", []string{"sz"}, "", 0, 0},
		{"10.255.41.102", "AP-SZ-Office", biz.TypeAP, "华南IT", []string{"wifi"}, "", 0, 0},
		{"10.255.41.103", "IPPhone-SZ-01", biz.TypePhone, "深圳前台", []string{"voip"}, "", 0, 0},
		{"10.255.41.104", "Cam-SZ-Lab", biz.TypeCamera, "深圳安防", []string{"cctv"}, "", 0, 0},
	}

	mountedServers := 0
	for _, p := range epPlans {
		e, ok := epByIP[p.ip]
		if !ok {
			fatalf("endpoint %s not discovered", p.ip)
		}
		e.Name = p.name
		e.Type = p.typ
		e.TypeManual = true
		e.Owner = p.owner
		e.Tags = p.tags
		e.Trust = biz.TrustTrusted
		if p.rackCode != "" {
			e.Rackable = true
		}
		if err := epRepo.Update(ctx, e); err != nil {
			fatalf("update endpoint %s: %v", p.ip, err)
		}
		if p.rackCode != "" {
			rk := rackByCode[p.rackCode]
			if _, err := rackUC.MountEndpoint(ctx, rk.ID, e.ID, p.uStart, p.uHeight, biz.RackSideFront); err != nil {
				fatalf("mount endpoint %s into %s U%d: %v", p.name, p.rackCode, p.uStart, err)
			}
			mountedServers++
		}
	}

	// 7. 生成几条示例告警与核心设备配置备份，让仪表盘/告警/备份页也丰满
	if core1 := devByIP["10.255.10.3"]; core1 != nil {
		_, _ = backupUC.Run(ctx, core1.ID, "manual")
	}
	if fw1 := devByIP["10.255.10.1"]; fw1 != nil {
		_, _ = backupUC.Run(ctx, fw1.ID, "manual")
	}
	if torA03 := devByIP["10.255.10.13"]; torA03 != nil {
		alertUC.Raise(ctx, &biz.Alert{
			Kind:      "high_temperature",
			Severity:  biz.SeverityWarning,
			Title:     "机柜 A03 汇聚交换机温度偏高 (46°C)",
			Message:   "BJ-SW-ToR-A03 (10.255.10.13) 当前温度 46°C，建议检查 A03 高密存储柜冷通道送风。",
			TargetKey: torA03.MgmtIP,
			DeviceID:  torA03.ID,
		})
	}

	// 8. 汇总打印验证信息
	scene, err := rackUC.GetScene(ctx, 0, 0)
	if err != nil {
		fatalf("get full rack scene: %v", err)
	}
	fmt.Printf("==> Seed complete!\n")
	fmt.Printf("    Sites:           %d\n", len(siteDefs))
	fmt.Printf("    Racks:           %d\n", len(scene.Racks))
	fmt.Printf("    Mounted Devices: %d\n", len(scene.Devices))
	fmt.Printf("    Mounted Servers: %d\n", mountedServers)
	fmt.Printf("    Total Endpoints: %d\n", len(epPlans))
	fmt.Printf("    3D Scene Links:  %d (network + server access)\n", len(scene.Links))
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "ERROR: "+format+"\n", args...)
	os.Exit(1)
}
