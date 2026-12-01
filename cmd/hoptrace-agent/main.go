package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	v1 "hoptrace/api/hoptrace/v1"
	"hoptrace/internal/biz"
	"hoptrace/internal/conf"
	"hoptrace/internal/data"
	"hoptrace/internal/data/snmpx"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/durationpb"
)

var (
	Version = "0.1.0"
)

func main() {
	var (
		serverAddr  = flag.String("server", envOr("HOPTRACE_AGENT_SERVER", "127.0.0.1:9000"), "central HopTrace gRPC server address")
		token       = flag.String("token", envOr("HOPTRACE_AGENT_TOKEN", ""), "agent authentication token (x-agent-token)")
		interval    = flag.Duration("interval", 5*time.Second, "task pull interval")
		concurrency = flag.Int("concurrency", 10, "max concurrent SNMP/SSH tasks")
		simulate    = flag.Bool("simulate", envOr("HOPTRACE_AGENT_SIMULATE", "false") == "true", "run in simulation mode")
		useTLS      = flag.Bool("tls", envOr("HOPTRACE_AGENT_TLS", "false") == "true", "enable TLS for gRPC connection")
		syslogAddr  = flag.String("syslog-addr", envOr("HOPTRACE_AGENT_SYSLOG_ADDR", ""), "optional local UDP syslog listen address to forward")
		once        = flag.Bool("once", false, "run one heartbeat+pull cycle and exit")
	)
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if strings.TrimSpace(*token) == "" {
		logger.Error("agent token is required via -token or HOPTRACE_AGENT_TOKEN")
		os.Exit(1)
	}

	var dialOpts []grpc.DialOption
	if *useTLS {
		dialOpts = append(dialOpts, grpc.WithTransportCredentials(credentials.NewClientTLSFromCert(nil, "")))
	} else {
		dialOpts = append(dialOpts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}

	conn, err := grpc.NewClient(*serverAddr, dialOpts...)
	if err != nil {
		logger.Error("grpc dial failed", "server", *serverAddr, "err", err)
		os.Exit(1)
	}
	defer conn.Close()

	client := v1.NewAgentServiceClient(conn)
	colCfg := &conf.Collector{
		Simulate:       *simulate,
		Timeout:        durationpb.New(3 * time.Second),
		Retries:        1,
		MaxRepetitions: 25,
		DeviceQps:      20,
	}
	collector := data.NewCollector(colCfg)
	ctrlExec := data.NewControlExecutor(colCfg)
	cfgFetcher := data.NewConfigFetcher(colCfg)

	hostname, _ := os.Hostname()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if strings.TrimSpace(*syslogAddr) != "" {
		go runSyslogForwarder(ctx, logger, *syslogAddr, client, *token)
	}

	logger.Info("hoptrace-agent starting", "version", Version, "server", *serverAddr, "simulate", *simulate)
	authCtx := func(parent context.Context) context.Context {
		return metadata.AppendToOutgoingContext(parent, "x-agent-token", *token)
	}

	runCycle := func() {
		hbCtx, cancel := context.WithTimeout(authCtx(ctx), 10*time.Second)
		hb, err := client.Heartbeat(hbCtx, &v1.AgentHeartbeatRequest{
			Version:  Version,
			Hostname: hostname,
			Ip:       localOutboundIP(),
		})
		cancel()
		if err != nil {
			logger.Warn("heartbeat failed", "err", err)
			return
		}
		logger.Debug("heartbeat ok", "agent", hb.GetName(), "site", hb.GetSite())

		pullCtx, cancel := context.WithTimeout(authCtx(ctx), 15*time.Second)
		resp, err := client.PullTasks(pullCtx, &v1.PullAgentTasksRequest{MaxTasks: int32(*concurrency)})
		cancel()
		if err != nil {
			logger.Warn("pull tasks failed", "err", err)
			return
		}
		tasks := resp.GetTasks()
		if len(tasks) == 0 {
			return
		}
		logger.Info("pulled tasks from center", "count", len(tasks))

		sem := make(chan struct{}, maxInt(*concurrency, 1))
		var (
			wg        sync.WaitGroup
			snapMu    sync.Mutex
			snapshots []*v1.AgentSnapshotItem
		)
		for _, task := range tasks {
			t := task
			sem <- struct{}{}
			wg.Add(1)
			go func() {
				defer func() { <-sem; wg.Done() }()
				switch t.GetKind() {
				case biz.AgentTaskPollDevice:
					item := executePollTask(ctx, collector, t, *simulate)
					snapMu.Lock()
					snapshots = append(snapshots, item)
					snapMu.Unlock()
				case biz.AgentTaskBackupConfig:
					ok, out, errStr := executeBackupTask(ctx, cfgFetcher, t)
					rCtx, rCancel := context.WithTimeout(authCtx(ctx), 15*time.Second)
					_, _ = client.ReportTaskResult(rCtx, &v1.ReportAgentTaskResultRequest{
						TaskId: t.GetId(), Ok: ok, Output: out, Error: errStr,
					})
					rCancel()
				case biz.AgentTaskExecControl:
					ok, out, errStr := executeControlTask(ctx, ctrlExec, t)
					rCtx, rCancel := context.WithTimeout(authCtx(ctx), 15*time.Second)
					_, _ = client.ReportTaskResult(rCtx, &v1.ReportAgentTaskResultRequest{
						TaskId: t.GetId(), Ok: ok, Output: out, Error: errStr,
					})
					rCancel()
				}
			}()
		}
		wg.Wait()

		if len(snapshots) > 0 {
			repCtx, repCancel := context.WithTimeout(authCtx(ctx), 30*time.Second)
			rep, err := client.ReportSnapshots(repCtx, &v1.ReportAgentSnapshotsRequest{Items: snapshots})
			repCancel()
			if err != nil {
				logger.Warn("report snapshots failed", "err", err)
			} else {
				logger.Info("reported snapshots", "accepted", rep.GetAccepted(), "sent", len(snapshots))
			}
		}
	}

	runCycle()
	if *once {
		return
	}
	ticker := time.NewTicker(*interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			logger.Info("hoptrace-agent shutting down")
			return
		case <-ticker.C:
			runCycle()
		}
	}
}

func executePollTask(ctx context.Context, col biz.Collector, t *v1.AgentTask, simulate bool) *v1.AgentSnapshotItem {
	item := &v1.AgentSnapshotItem{
		TaskId:      t.GetId(),
		DeviceId:    t.GetDeviceId(),
		MgmtIp:      t.GetMgmtIp(),
		CollectedAt: time.Now().Unix(),
	}
	sc := t.GetSnmpCred()
	if sc == nil {
		item.Error = "missing snmp credential in task"
		return item
	}
	cred := &biz.Credential{
		Version:      sc.GetVersion(),
		Community:    sc.GetCommunity(),
		Username:     sc.GetUsername(),
		AuthProtocol: sc.GetAuthProtocol(),
		AuthPassword: sc.GetAuthPassword(),
		PrivProtocol: sc.GetPrivProtocol(),
		PrivPassword: sc.GetPrivPassword(),
		Port:         int(sc.GetPort()),
	}
	taskCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	snap, err := col.Collect(taskCtx, biz.Target{
		IP:         t.GetMgmtIp(),
		Port:       int(t.GetSnmpPort()),
		Credential: cred,
	})
	if err != nil {
		item.Error = err.Error()
		return item
	}
	if snap.PingRttMs == 0 {
		snap.PingRttMs, snap.PingLossPct = snmpx.MeasurePing(taskCtx, t.GetMgmtIp(), simulate)
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		item.Error = err.Error()
		return item
	}
	item.PingRttMs = snap.PingRttMs
	item.PingLossPct = snap.PingLossPct
	item.SnapshotJson = string(raw)
	return item
}

func executeBackupTask(ctx context.Context, fetcher biz.ConfigFetcher, t *v1.AgentTask) (bool, string, string) {
	dev := &biz.Device{
		ID:     uint(t.GetDeviceId()),
		Name:   t.GetMgmtIp(),
		MgmtIP: t.GetMgmtIp(),
		Vendor: t.GetVendor(),
		Family: t.GetFamily(),
	}
	var cred *biz.WriteCredential
	if wc := t.GetWriteCred(); wc != nil {
		cred = &biz.WriteCredential{
			Protocol:       wc.GetProtocol(),
			Username:       wc.GetUsername(),
			Password:       wc.GetPassword(),
			Port:           int(wc.GetPort()),
			PrivateKey:     wc.GetPrivateKey(),
			EnablePassword: wc.GetEnablePassword(),
		}
	}
	taskCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	content, err := fetcher.FetchRunningConfig(taskCtx, dev, cred)
	if err != nil {
		return false, "", err.Error()
	}
	return true, content, ""
}

func executeControlTask(ctx context.Context, exec biz.ControlExecutor, t *v1.AgentTask) (bool, string, string) {
	dev := &biz.Device{
		ID:       uint(t.GetDeviceId()),
		Name:     t.GetMgmtIp(),
		MgmtIP:   t.GetMgmtIp(),
		SNMPPort: int(t.GetSnmpPort()),
		Vendor:   t.GetVendor(),
		Family:   t.GetFamily(),
	}
	var cred *biz.WriteCredential
	if wc := t.GetWriteCred(); wc != nil {
		cred = &biz.WriteCredential{
			Protocol:       wc.GetProtocol(),
			Username:       wc.GetUsername(),
			Password:       wc.GetPassword(),
			Port:           int(wc.GetPort()),
			PrivateKey:     wc.GetPrivateKey(),
			EnablePassword: wc.GetEnablePassword(),
		}
	}
	taskCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.Execute(taskCtx, dev, cred, t.GetCommands(), t.GetProtocol())
	if err != nil {
		return false, out, err.Error()
	}
	return true, out, ""
}

func runSyslogForwarder(ctx context.Context, logger *slog.Logger, addr string, client v1.AgentServiceClient, token string) {
	pc, err := net.ListenPacket("udp", addr)
	if err != nil {
		logger.Warn("agent syslog listener failed", "addr", addr, "err", err)
		return
	}
	defer pc.Close()
	go func() {
		<-ctx.Done()
		_ = pc.Close()
	}()
	buf := make([]byte, 4096)
	for {
		n, raddr, err := pc.ReadFrom(buf)
		if err != nil {
			return
		}
		ip := raddr.String()
		if h, _, splitErr := net.SplitHostPort(ip); splitErr == nil {
			ip = h
		}
		fCtx, cancel := context.WithTimeout(metadata.AppendToOutgoingContext(ctx, "x-agent-token", token), 5*time.Second)
		_, _ = client.ReportEvents(fCtx, &v1.ReportAgentEventsRequest{
			Syslogs: []*v1.AgentSyslogEvent{{
				SourceIp:   ip,
				RawMessage: strings.TrimSpace(string(buf[:n])),
				ReceivedAt: time.Now().Unix(),
			}},
		})
		cancel()
	}
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func localOutboundIP() string {
	conn, err := net.DialTimeout("udp", "8.8.8.8:80", 300*time.Millisecond)
	if err != nil {
		return ""
	}
	defer conn.Close()
	if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok {
		return addr.IP.String()
	}
	return ""
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

var _ = fmt.Sprintf
