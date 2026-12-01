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
	"gopkg.in/yaml.v3"
)

var (
	Version = "0.1.0"
)

// AgentConfig 对应 configs/agent-config.yaml。
type AgentConfig struct {
	Server struct {
		Addr  string `yaml:"addr"`
		TLS   bool   `yaml:"tls"`
		Token string `yaml:"token"`
	} `yaml:"server"`
	Agent struct {
		Interval    string `yaml:"interval"`
		Concurrency int    `yaml:"concurrency"`
		LogLevel    string `yaml:"log_level"`
		LogFormat   string `yaml:"log_format"`
	} `yaml:"agent"`
	Collector struct {
		Simulate       bool   `yaml:"simulate"`
		Timeout        string `yaml:"timeout"`
		Retries        int    `yaml:"retries"`
		MaxRepetitions int    `yaml:"max_repetitions"`
		DeviceQPS      int    `yaml:"device_qps"`
	} `yaml:"collector"`
	Syslog struct {
		ListenAddr string `yaml:"listen_addr"`
	} `yaml:"syslog"`
}

func defaultAgentConfig() AgentConfig {
	var cfg AgentConfig
	cfg.Server.Addr = "127.0.0.1:9000"
	cfg.Agent.Interval = "5s"
	cfg.Agent.Concurrency = 10
	cfg.Agent.LogLevel = "info"
	cfg.Agent.LogFormat = "text"
	cfg.Collector.Timeout = "3s"
	cfg.Collector.Retries = 1
	cfg.Collector.MaxRepetitions = 25
	cfg.Collector.DeviceQPS = 20
	return cfg
}

func loadAgentConfig(path string, explicit bool) (AgentConfig, error) {
	cfg := defaultAgentConfig()
	if strings.TrimSpace(path) != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			if explicit || !os.IsNotExist(err) {
				return cfg, fmt.Errorf("read config %s: %w", path, err)
			}
		} else if len(strings.TrimSpace(string(raw))) > 0 {
			if err := yaml.Unmarshal(raw, &cfg); err != nil {
				return cfg, fmt.Errorf("parse yaml %s: %w", path, err)
			}
		}
	}
	// 环境变量覆盖 YAML
	if v := strings.TrimSpace(os.Getenv("HOPTRACE_AGENT_SERVER")); v != "" {
		cfg.Server.Addr = v
	}
	if v := strings.TrimSpace(os.Getenv("HOPTRACE_AGENT_TOKEN")); v != "" {
		cfg.Server.Token = v
	}
	if v := strings.TrimSpace(os.Getenv("HOPTRACE_AGENT_TLS")); v != "" {
		cfg.Server.TLS = strings.EqualFold(v, "true") || v == "1"
	}
	if v := strings.TrimSpace(os.Getenv("HOPTRACE_AGENT_SIMULATE")); v != "" {
		cfg.Collector.Simulate = strings.EqualFold(v, "true") || v == "1"
	}
	if v := strings.TrimSpace(os.Getenv("HOPTRACE_AGENT_SYSLOG_ADDR")); v != "" {
		cfg.Syslog.ListenAddr = v
	}
	if v := strings.TrimSpace(os.Getenv("HOPTRACE_AGENT_INTERVAL")); v != "" {
		cfg.Agent.Interval = v
	}
	return cfg, nil
}

func parseDurationOr(s string, fallback time.Duration) time.Duration {
	if d, err := time.ParseDuration(strings.TrimSpace(s)); err == nil && d > 0 {
		return d
	}
	return fallback
}

func parseLogLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func main() {
	var (
		confPath    = flag.String("conf", "configs/agent-config.yaml", "path to agent YAML config file")
		serverAddr  = flag.String("server", "", "central HopTrace gRPC server address (overrides config)")
		token       = flag.String("token", "", "agent authentication token (overrides config)")
		interval    = flag.Duration("interval", 0, "task pull interval (overrides config)")
		concurrency = flag.Int("concurrency", 0, "max concurrent SNMP/SSH tasks (overrides config)")
		simulate    = flag.Bool("simulate", false, "run in simulation mode (overrides config)")
		useTLS      = flag.Bool("tls", false, "enable TLS for gRPC connection (overrides config)")
		syslogAddr  = flag.String("syslog-addr", "", "optional local UDP syslog listen address to forward (overrides config)")
		once        = flag.Bool("once", false, "run one heartbeat+pull cycle and exit")
	)
	flag.Parse()

	explicitFlags := map[string]bool{}
	flag.Visit(func(f *flag.Flag) {
		explicitFlags[f.Name] = true
	})

	cfg, err := loadAgentConfig(*confPath, explicitFlags["conf"])
	if err != nil {
		fmt.Fprintf(os.Stderr, "hoptrace-agent config error: %v\n", err)
		os.Exit(1)
	}
	if explicitFlags["server"] {
		cfg.Server.Addr = *serverAddr
	}
	if explicitFlags["token"] {
		cfg.Server.Token = *token
	}
	if explicitFlags["tls"] {
		cfg.Server.TLS = *useTLS
	}
	if explicitFlags["interval"] && *interval > 0 {
		cfg.Agent.Interval = interval.String()
	}
	if explicitFlags["concurrency"] && *concurrency > 0 {
		cfg.Agent.Concurrency = *concurrency
	}
	if explicitFlags["simulate"] {
		cfg.Collector.Simulate = *simulate
	}
	if explicitFlags["syslog-addr"] {
		cfg.Syslog.ListenAddr = *syslogAddr
	}

	handlerOpts := &slog.HandlerOptions{Level: parseLogLevel(cfg.Agent.LogLevel)}
	var handler slog.Handler = slog.NewTextHandler(os.Stdout, handlerOpts)
	if strings.EqualFold(strings.TrimSpace(cfg.Agent.LogFormat), "json") {
		handler = slog.NewJSONHandler(os.Stdout, handlerOpts)
	}
	logger := slog.New(handler)
	slog.SetDefault(logger)

	if strings.TrimSpace(cfg.Server.Token) == "" {
		logger.Error("agent token is required via config (server.token), -token, or HOPTRACE_AGENT_TOKEN")
		os.Exit(1)
	}

	pullInterval := parseDurationOr(cfg.Agent.Interval, 5*time.Second)
	snmpTimeout := parseDurationOr(cfg.Collector.Timeout, 3*time.Second)
	maxConc := maxInt(cfg.Agent.Concurrency, 1)

	var dialOpts []grpc.DialOption
	if cfg.Server.TLS {
		dialOpts = append(dialOpts, grpc.WithTransportCredentials(credentials.NewClientTLSFromCert(nil, "")))
	} else {
		dialOpts = append(dialOpts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}

	conn, err := grpc.NewClient(cfg.Server.Addr, dialOpts...)
	if err != nil {
		logger.Error("grpc dial failed", "server", cfg.Server.Addr, "err", err)
		os.Exit(1)
	}
	defer conn.Close()

	client := v1.NewAgentServiceClient(conn)
	colCfg := &conf.Collector{
		Simulate:       cfg.Collector.Simulate,
		Timeout:        durationpb.New(snmpTimeout),
		Retries:        int32(maxInt(cfg.Collector.Retries, 1)),
		MaxRepetitions: int32(maxInt(cfg.Collector.MaxRepetitions, 10)),
		DeviceQps:      int32(maxInt(cfg.Collector.DeviceQPS, 1)),
	}
	collector := data.NewCollector(colCfg)
	ctrlExec := data.NewControlExecutor(colCfg)
	cfgFetcher := data.NewConfigFetcher(colCfg)

	hostname, _ := os.Hostname()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if strings.TrimSpace(cfg.Syslog.ListenAddr) != "" {
		go runSyslogForwarder(ctx, logger, cfg.Syslog.ListenAddr, client, cfg.Server.Token)
	}

	logger.Info("hoptrace-agent starting",
		"version", Version,
		"conf", *confPath,
		"server", cfg.Server.Addr,
		"tls", cfg.Server.TLS,
		"interval", pullInterval.String(),
		"concurrency", maxConc,
		"simulate", cfg.Collector.Simulate,
	)
	authCtx := func(parent context.Context) context.Context {
		return metadata.AppendToOutgoingContext(parent, "x-agent-token", cfg.Server.Token)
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
		resp, err := client.PullTasks(pullCtx, &v1.PullAgentTasksRequest{MaxTasks: int32(maxConc)})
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

		sem := make(chan struct{}, maxConc)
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
					item := executePollTask(ctx, collector, t, cfg.Collector.Simulate)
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
	ticker := time.NewTicker(pullInterval)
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
