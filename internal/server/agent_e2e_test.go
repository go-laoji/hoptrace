package server

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"hoptrace/internal/biz"
	"hoptrace/internal/conf"
	"hoptrace/internal/data"
	"hoptrace/internal/data/snmpx"
	"hoptrace/internal/data/snmpx/sim"
)

func TestAgentDispatchAndSnapshotReportFlow(t *testing.T) {
	ctx := context.Background()
	d, cleanup, err := data.NewData(&conf.Data{
		Database: &conf.Data_Database{Driver: "sqlite", Source: ":memory:", AutoMigrate: true},
	}, &conf.Security{SecretKey: "agent-e2e-secret"})
	if err != nil {
		t.Fatalf("NewData: %v", err)
	}
	defer cleanup()

	credRepo := data.NewCredentialRepo(d)
	devRepo := data.NewDeviceRepo(d)
	topoRepo := data.NewTopologyRepo(d)
	epRepo := data.NewEndpointRepo(d)
	siteRepo := data.NewSiteRepo(d)
	ctrlRepo := data.NewControlRepo(d)
	backupRepo := data.NewBackupRepo(d)
	alertRepo := data.NewAlertRepo(d)
	agentRepo := data.NewAgentRepo(d)

	bus := biz.NewEventBus()
	opts := biz.Options{PollInterval: 5 * time.Minute, Concurrency: 4}
	col := snmpx.NewCollector(sim.NewDialer())
	col.Simulate = true

	alertUC := biz.NewAlertUsecase(alertRepo, data.NewAlertNotifier(), bus)
	topoUC := biz.NewTopologyUsecase(devRepo, topoRepo, epRepo, nil, opts)
	epUC := biz.NewEndpointUsecase(epRepo, devRepo, alertUC, opts)
	pollUC := biz.NewPollUsecase(devRepo, credRepo, col, topoUC, epUC, alertUC, bus, opts)
	ctrlUC := biz.NewControlUsecase(ctrlRepo, devRepo, epRepo, data.NewControlExecutor(&conf.Collector{Simulate: true}))
	backupUC := biz.NewBackupUsecase(backupRepo, devRepo, ctrlRepo, data.NewConfigFetcher(&conf.Collector{Simulate: true}))
	agentUC := biz.NewAgentUsecase(agentRepo, devRepo, siteRepo, credRepo, ctrlRepo, backupRepo, alertUC, pollUC, backupUC, ctrlUC, opts)

	// 1. 创建远程 Agent 并获取一次性令牌
	ag, rawToken, err := agentUC.Create(ctx, "Agent-SH-Branch", "上海分支机构", "分支远程采集器")
	if err != nil || rawToken == "" {
		t.Fatalf("create agent: err=%v tok=%q", err, rawToken)
	}
	if _, _, err := agentUC.Heartbeat(ctx, rawToken, "0.1.0", "sh-agent-01", "10.30.0.10"); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}

	// 2. 创建凭据与绑定该 Agent 的分支设备
	cred, _ := credRepo.Save(ctx, &biz.Credential{Name: "sh-ro", Version: "v2c", Community: "public", Port: 161})
	dev, err := devRepo.Create(ctx, &biz.Device{
		Name: "SW-Acc-F1-A", MgmtIP: "10.255.0.11", SNMPPort: 161,
		CredentialID: cred.ID, Managed: true, Status: biz.StatusUnknown, AgentID: ag.ID,
	})
	if err != nil {
		t.Fatalf("create device: %v", err)
	}

	// 3. 触发轮询 -> 应入队给远程 Agent 而非中心直连
	if err := pollUC.PollDevice(ctx, dev.ID); err != nil {
		t.Fatalf("PollDevice dispatch: %v", err)
	}
	tasks, err := agentUC.PullTasks(ctx, rawToken, 10)
	if err != nil || len(tasks) != 1 || tasks[0].Kind != biz.AgentTaskPollDevice || tasks[0].SNMPCred == nil {
		t.Fatalf("PullTasks expected 1 poll task with cred, got err=%v len=%d", err, len(tasks))
	}

	// 4. 模拟 Agent 本地采集并上报快照
	snap, err := col.Collect(ctx, biz.Target{IP: dev.MgmtIP, Port: 161, Credential: tasks[0].SNMPCred})
	if err != nil {
		t.Fatalf("agent local collect: %v", err)
	}
	rawSnap, _ := json.Marshal(snap)
	accepted, err := agentUC.ReportSnapshots(ctx, rawToken, []biz.AgentSnapshotReport{{
		TaskID:       tasks[0].ID,
		DeviceID:     dev.ID,
		MgmtIP:       dev.MgmtIP,
		PingRttMs:    snap.PingRttMs,
		SnapshotJSON: string(rawSnap),
	}})
	if err != nil || accepted != 1 {
		t.Fatalf("ReportSnapshots: err=%v accepted=%d", err, accepted)
	}
	gotDev, _ := devRepo.Get(ctx, dev.ID)
	if gotDev.Status != biz.StatusOnline || gotDev.InterfaceCount == 0 {
		t.Fatalf("expected device online with interfaces after agent report, got status=%s ifc=%d", gotDev.Status, gotDev.InterfaceCount)
	}

	// 5. 触发远程备份 -> 入队并由 Agent 回传结果
	qBak, err := backupUC.Run(ctx, dev.ID, "manual")
	if err != nil || qBak.Status != "queued" {
		t.Fatalf("expected backup queued to agent, got err=%v status=%v", err, qBak)
	}
	bTasks, _ := agentUC.PullTasks(ctx, rawToken, 10)
	if len(bTasks) != 1 || bTasks[0].Kind != biz.AgentTaskBackupConfig {
		t.Fatalf("expected 1 backup task, got %d", len(bTasks))
	}
	if err := agentUC.ReportTaskResult(ctx, rawToken, bTasks[0].ID, true, "#\nsysname SW-Acc-F1-A\nreturn\n", ""); err != nil {
		t.Fatalf("ReportTaskResult backup: %v", err)
	}
	latest, _ := backupRepo.LatestBackup(ctx, dev.ID)
	if latest == nil || latest.Status != "ok" {
		t.Fatalf("expected saved ok backup from agent, got %+v", latest)
	}
}
