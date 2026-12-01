package biz

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ReportRiskItem 巡检风险项。
type ReportRiskItem struct {
	Category   string `json:"category"` // spof / optical / poe / ipam / alert / backup
	Severity   string `json:"severity"` // critical / warning / info
	Target     string `json:"target"`
	Detail     string `json:"detail"`
	Suggestion string `json:"suggestion"`
}

// InspectionReport 网络健康巡检报告 DO。
type InspectionReport struct {
	ID                uint
	Title             string
	Site              string
	Period            string // instant / daily / weekly / monthly
	HealthScore       int
	Summary           string
	DevicesTotal      int64
	DevicesOnline     int64
	DevicesOffline    int64
	EndpointsTotal    int64
	EndpointsOnline   int64
	OpenAlerts        int64
	CriticalAlerts    int64
	IPConflicts       int64
	BindingViolations int64
	OpticalWarnings   int64
	BackupChanges7d   int64
	Risks             []ReportRiskItem
	TopInterfaces     []*HotInterface
	ContentMarkdown   string
	CreatedBy         string
	CreatedAt         time.Time
}

// ReportRepo 巡检报告仓储。
type ReportRepo interface {
	Create(ctx context.Context, r *InspectionReport) (*InspectionReport, error)
	Get(ctx context.Context, id uint) (*InspectionReport, error)
	List(ctx context.Context, site string, page, size int) ([]*InspectionReport, int64, error)
	Delete(ctx context.Context, id uint) error
}

// ReportUsecase 一键网络健康巡检报告生成器。
type ReportUsecase struct {
	repo      ReportRepo
	devices   DeviceRepo
	endpoints EndpointRepo
	topo      TopologyRepo
	alerts    AlertRepo
	backups   BackupRepo
	ipam      *IpamUsecase
	stats     StatsRepo
}

func NewReportUsecase(
	repo ReportRepo,
	devices DeviceRepo,
	endpoints EndpointRepo,
	topo TopologyRepo,
	alerts AlertRepo,
	backups BackupRepo,
	ipam *IpamUsecase,
	stats StatsRepo,
) *ReportUsecase {
	return &ReportUsecase{
		repo:      repo,
		devices:   devices,
		endpoints: endpoints,
		topo:      topo,
		alerts:    alerts,
		backups:   backups,
		ipam:      ipam,
		stats:     stats,
	}
}

func (uc *ReportUsecase) List(ctx context.Context, site string, page, size int) ([]*InspectionReport, int64, error) {
	return uc.repo.List(ctx, strings.TrimSpace(site), page, size)
}

func (uc *ReportUsecase) Get(ctx context.Context, id uint) (*InspectionReport, error) {
	return uc.repo.Get(ctx, id)
}

func (uc *ReportUsecase) Delete(ctx context.Context, id uint) error {
	return uc.repo.Delete(ctx, id)
}

func (uc *ReportUsecase) Generate(ctx context.Context, title, site, period, createdBy string) (*InspectionReport, error) {
	now := time.Now()
	site = strings.TrimSpace(site)
	period = strings.TrimSpace(period)
	if period == "" {
		period = "instant"
	}
	if strings.TrimSpace(title) == "" {
		scope := "全网"
		if site != "" {
			scope = site
		}
		title = fmt.Sprintf("%s网络健康巡检报告 (%s)", scope, now.Format("2006-01-02 15:04"))
	}

	devs, err := uc.devices.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	ifs, err := uc.devices.ListAllInterfaces(ctx)
	if err != nil {
		return nil, err
	}
	eps, err := uc.endpoints.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	links, _ := uc.topo.ListLinks(ctx)

	devByID := map[uint]*Device{}
	inScopeDev := map[uint]bool{}
	var devTotal, devOnline, devOffline int64
	var risks []ReportRiskItem

	for _, d := range devs {
		if site != "" && d.Site != site {
			continue
		}
		devByID[d.ID] = d
		inScopeDev[d.ID] = true
		devTotal++
		if d.Status == StatusOnline {
			devOnline++
		} else {
			devOffline++
			if d.Managed {
				risks = append(risks, ReportRiskItem{
					Category:   "alert",
					Severity:   SeverityCritical,
					Target:     firstNonEmpty(d.Name, d.MgmtIP),
					Detail:     fmt.Sprintf("已纳管设备离线 (IP: %s, 角色: %s)", d.MgmtIP, d.Role),
					Suggestion: "排查设备上联链路、电源供电及 SNMP 可达性",
				})
			}
		}
		if d.PoeBudgetW > 0 && d.PoeUsedW*100/d.PoeBudgetW >= 85 {
			risks = append(risks, ReportRiskItem{
				Category:   "poe",
				Severity:   SeverityWarning,
				Target:     firstNonEmpty(d.Name, d.MgmtIP),
				Detail:     fmt.Sprintf("PoE 供电负载过高 (%dW / %dW, %d%%)", d.PoeUsedW, d.PoeBudgetW, d.PoeUsedW*100/d.PoeBudgetW),
				Suggestion: "核查下挂 AP/摄像头功耗，避免新增 PoE 终端导致供电过载重启",
			})
		}
		if d.CPUUsage >= 85 || d.MemUsage >= 85 {
			risks = append(risks, ReportRiskItem{
				Category:   "alert",
				Severity:   SeverityWarning,
				Target:     firstNonEmpty(d.Name, d.MgmtIP),
				Detail:     fmt.Sprintf("设备资源负载偏高 (CPU %d%% / 内存 %d%%)", d.CPUUsage, d.MemUsage),
				Suggestion: "检查是否存在广播风暴、路由震荡或异常 SNMP 轮询压力",
			})
		}
	}

	var epTotal, epOnline int64
	for _, e := range eps {
		if site != "" && e.Site != site && !inScopeDev[e.DeviceID] {
			continue
		}
		epTotal++
		if e.Status == EndpointOnline {
			epOnline++
		}
	}

	// 光模块衰耗 & 高负载端口 TopN
	var opticalWarnings int64
	var hotList []*HotInterface
	for _, it := range ifs {
		if !inScopeDev[it.DeviceID] {
			continue
		}
		d := devByID[it.DeviceID]
		dName := firstNonEmpty(d.Name, d.MgmtIP)
		if it.OpticalPresent && (it.OpticalRxDbm < -20 || it.OpticalTempC > 70) {
			opticalWarnings++
			sev := SeverityWarning
			if it.OpticalRxDbm < -25 {
				sev = SeverityCritical
			}
			risks = append(risks, ReportRiskItem{
				Category:   "optical",
				Severity:   sev,
				Target:     fmt.Sprintf("%s %s", dName, it.Name),
				Detail:     fmt.Sprintf("光模块健康异常 (Rx: %.1f dBm, Tx: %.1f dBm, 温度: %.1f°C)", it.OpticalRxDbm, it.OpticalTxDbm, it.OpticalTempC),
				Suggestion: "清洁光纤尾纤法兰或更换老化光模块，防止链路闪断",
			})
		}
		if it.OperStatus == "up" && (it.InBps > 0 || it.OutBps > 0 || it.InErrors > 0 || it.OutErrors > 0) {
			lvl := "normal"
			if it.UtilizationPct >= 80 || it.InErrors+it.OutErrors >= 100 {
				lvl = "critical"
			} else if it.UtilizationPct >= 50 || it.InErrors+it.OutErrors > 0 {
				lvl = "warning"
			}
			hotList = append(hotList, &HotInterface{
				DeviceID:       it.DeviceID,
				DeviceName:     dName,
				DeviceIP:       d.MgmtIP,
				IfIndex:        it.IfIndex,
				IfName:         it.Name,
				Kind:           it.Kind,
				SpeedMbps:      it.SpeedMbps,
				InBps:          it.InBps,
				OutBps:         it.OutBps,
				TotalBps:       it.InBps + it.OutBps,
				UtilizationPct: it.UtilizationPct,
				InErrors:       it.InErrors,
				OutErrors:      it.OutErrors,
				Level:          lvl,
			})
		}
	}
	sort.Slice(hotList, func(i, j int) bool {
		if hotList[i].UtilizationPct != hotList[j].UtilizationPct {
			return hotList[i].UtilizationPct > hotList[j].UtilizationPct
		}
		return hotList[i].TotalBps > hotList[j].TotalBps
	})
	if len(hotList) > 10 {
		hotList = hotList[:10]
	}

	// 单点故障风险评估 (SPOF): 核心/汇聚交换机若仅有 <=1 条活跃链路且无 HA 双机角色
	activeDeg := map[uint]int{}
	for _, l := range links {
		if l.Status == LinkUp {
			activeDeg[l.ADeviceID]++
			activeDeg[l.BDeviceID]++
		}
	}
	for _, d := range devByID {
		if !d.Managed {
			continue
		}
		if (d.Role == RoleCore || d.Role == RoleAggregation || d.Role == RoleFirewall) && activeDeg[d.ID] <= 1 && d.HARole == "" {
			risks = append(risks, ReportRiskItem{
				Category:   "spof",
				Severity:   SeverityWarning,
				Target:     firstNonEmpty(d.Name, d.MgmtIP),
				Detail:     fmt.Sprintf("关键节点 (%s) 仅存在 %d 条活跃互联链路且未检测到双机冗余", d.Role, activeDeg[d.ID]),
				Suggestion: "建议规划双上联 Eth-Trunk/Port-Channel 或 VRRP/堆叠冗余以消除单点故障",
			})
		}
	}

	// 未恢复告警统计
	var openAlerts, criticalAlerts int64
	if uc.alerts != nil {
		if list, _, err := uc.alerts.ListAlerts(ctx, AlertFilter{Status: AlertOpen, Site: site}, 1, 500); err == nil {
			for _, a := range list {
				if a.Suppressed {
					continue
				}
				openAlerts++
				if a.Severity == SeverityCritical {
					criticalAlerts++
				}
			}
		}
	}

	// IPAM 冲突与合规违例
	var ipConflicts, bindingViolations int64
	if uc.ipam != nil {
		if anoms, err := uc.ipam.ListAnomalies(ctx); err == nil {
			for _, a := range anoms {
				if a.Kind == "ip_conflict" {
					ipConflicts++
					risks = append(risks, ReportRiskItem{
						Category:   "ipam",
						Severity:   SeverityCritical,
						Target:     a.Target,
						Detail:     a.Detail,
						Suggestion: "在 IPAM 中定位冲突 MAC 所在交换机端口并核实静态 IP 分配",
					})
				}
			}
		}
		if bindings, err := uc.ipam.ListBindings(ctx, site, "violated", ""); err == nil {
			bindingViolations = int64(len(bindings))
			for _, b := range bindings {
				risks = append(risks, ReportRiskItem{
					Category:   "ipam",
					Severity:   SeverityWarning,
					Target:     b.IP,
					Detail:     firstNonEmpty(b.ViolationDetail, fmt.Sprintf("IP-MAC-Port 基线绑定违例 (%s / %s)", b.IP, b.MAC)),
					Suggestion: "核实终端是否非法替换或私接端口，必要时通过管控中心执行端口隔离",
				})
			}
		}
	}

	// 近 7 天配置变更次数
	var backupChanges7d int64
	if uc.backups != nil {
		cutoff := now.Add(-7 * 24 * time.Hour)
		if bks, _, err := uc.backups.ListBackups(ctx, 0, 1, 200); err == nil {
			for _, b := range bks {
				if b.CreatedAt.After(cutoff) && b.Changed && (site == "" || inScopeDev[b.DeviceID]) {
					backupChanges7d++
				}
			}
		}
	}

	// 综合健康评分 (0 - 100)
	score := 100
	score -= int(devOffline) * 8
	score -= int(criticalAlerts) * 5
	score -= int(openAlerts-criticalAlerts) * 2
	score -= int(ipConflicts) * 6
	score -= int(bindingViolations) * 3
	score -= int(opticalWarnings) * 3
	if score < 0 {
		score = 0
	}

	summary := fmt.Sprintf("本次巡检覆盖 %d 台网络设备（在线 %d / 离线 %d）与 %d 台接入终端（在线 %d），发现 %d 条未恢复告警、%d 处 IP 冲突、%d 项绑定违例及 %d 处光衰异常，综合健康评分 %d 分。",
		devTotal, devOnline, devOffline, epTotal, epOnline, openAlerts, ipConflicts, bindingViolations, opticalWarnings, score)

	var md strings.Builder
	fmt.Fprintf(&md, "# %s\n\n", title)
	fmt.Fprintf(&md, "- **生成时间**：%s\n", now.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&md, "- **巡检范围**：%s\n", firstNonEmpty(site, "全网所有站点"))
	fmt.Fprintf(&md, "- **健康评分**：**%d / 100**\n\n", score)
	fmt.Fprintf(&md, "## 一、核心指标概览\n\n")
	fmt.Fprintf(&md, "| 指标 | 数值 |\n| :--- | ---: |\n")
	fmt.Fprintf(&md, "| 网络设备（在线 / 总数） | %d / %d |\n", devOnline, devTotal)
	fmt.Fprintf(&md, "| 接入终端（在线 / 总数） | %d / %d |\n", epOnline, epTotal)
	fmt.Fprintf(&md, "| 未恢复告警（严重 / 总计） | %d / %d |\n", criticalAlerts, openAlerts)
	fmt.Fprintf(&md, "| IP 冲突 / 绑定违例 | %d / %d |\n", ipConflicts, bindingViolations)
	fmt.Fprintf(&md, "| 光模块衰耗告警 | %d |\n", opticalWarnings)
	fmt.Fprintf(&md, "| 近 7 天配置变更次数 | %d |\n\n", backupChanges7d)

	if len(risks) > 0 {
		fmt.Fprintf(&md, "## 二、风险项与整改建议 (%d)\n\n", len(risks))
		for i, r := range risks {
			fmt.Fprintf(&md, "%d. **[%s / %s] %s**：%s\n   - 建议：%s\n", i+1, strings.ToUpper(r.Severity), r.Category, r.Target, r.Detail, r.Suggestion)
		}
		md.WriteString("\n")
	} else {
		md.WriteString("## 二、风险项与整改建议\n\n当前未发现显著网络风险，运行状态良好。\n\n")
	}

	if len(hotList) > 0 {
		fmt.Fprintf(&md, "## 三、高负载接口 Top %d\n\n", len(hotList))
		md.WriteString("| 设备 | 接口 | 利用率 | 入/出速率 (Mbps) | 错包 (In/Out) |\n| :--- | :--- | ---: | ---: | ---: |\n")
		for _, h := range hotList {
			fmt.Fprintf(&md, "| %s | %s | %.1f%% | %.2f / %.2f | %d / %d |\n",
				h.DeviceName, h.IfName, h.UtilizationPct, float64(h.InBps)/1e6, float64(h.OutBps)/1e6, h.InErrors, h.OutErrors)
		}
	}

	rep := &InspectionReport{
		Title:             title,
		Site:              site,
		Period:            period,
		HealthScore:       score,
		Summary:           summary,
		DevicesTotal:      devTotal,
		DevicesOnline:     devOnline,
		DevicesOffline:    devOffline,
		EndpointsTotal:    epTotal,
		EndpointsOnline:   epOnline,
		OpenAlerts:        openAlerts,
		CriticalAlerts:    criticalAlerts,
		IPConflicts:       ipConflicts,
		BindingViolations: bindingViolations,
		OpticalWarnings:   opticalWarnings,
		BackupChanges7d:   backupChanges7d,
		Risks:             risks,
		TopInterfaces:     hotList,
		ContentMarkdown:   md.String(),
		CreatedBy:         firstNonEmpty(createdBy, "system"),
		CreatedAt:         now,
	}
	return uc.repo.Create(ctx, rep)
}
