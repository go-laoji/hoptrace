package biz

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"hoptrace/internal/conf"
)

// RuntimeStats 运行时核心数据库统计指标(供 Prometheus 暴露)。
type RuntimeStats struct {
	DevicesOnline    int64 `json:"devices_online"`
	DevicesOffline   int64 `json:"devices_offline"`
	DevicesUnmanaged int64 `json:"devices_unmanaged"`
	EndpointsOnline  int64 `json:"endpoints_online"`
	EndpointsOffline int64 `json:"endpoints_offline"`
	AlertsOpen       int64 `json:"alerts_open"`
	AgentsOnline     int64 `json:"agents_online"`
	DevicesAvgPingMs float64 `json:"devices_avg_ping_ms"`
}

// PruneOptions 历史表生命周期清理参数。
type PruneOptions struct {
	RetentionDays       int
	MetricRetentionDays int
	MaxBackupsPerDevice int
}

// SystemRepo 数据库健康探测、轻量级汇总指标与历史数据清理接口。
type SystemRepo interface {
	Ping(ctx context.Context) error
	RuntimeStats(ctx context.Context) (RuntimeStats, error)
	PruneHistory(ctx context.Context, opts PruneOptions) (int64, error)
	LatestScheduledBackupAt(ctx context.Context) (time.Time, error)
}

// Telemetry 平台自监控指标收集器(线程安全无锁原子计数)。
type Telemetry struct {
	sys            SystemRepo
	remoteWriteURL string

	pollCycles     atomic.Int64
	pollDevices    atomic.Int64
	pollErrors     atomic.Int64
	pollLastDurMs  atomic.Int64
	pollLastAtUnix atomic.Int64

	httpRequests atomic.Int64
	httpErrors   atomic.Int64

	trapReceived atomic.Int64
	trapIgnored  atomic.Int64

	syslogReceived atomic.Int64
	syslogDropped  atomic.Int64
}

func NewTelemetry(c *conf.Collector, sys SystemRepo) *Telemetry {
	var remoteURL string
	if c != nil {
		remoteURL = strings.TrimSpace(c.GetRemoteWriteUrl())
	}
	return &Telemetry{
		sys:            sys,
		remoteWriteURL: remoteURL,
	}
}

func (t *Telemetry) RecordPoll(devices int, dur time.Duration, err error) {
	if t == nil {
		return
	}
	t.pollCycles.Add(1)
	if devices > 0 {
		t.pollDevices.Add(int64(devices))
	}
	if err != nil {
		t.pollErrors.Add(1)
	}
	t.pollLastDurMs.Store(dur.Milliseconds())
	t.pollLastAtUnix.Store(time.Now().Unix())
	if t.remoteWriteURL != "" {
		go t.pushRemoteSummary()
	}
}

func (t *Telemetry) RecordHTTP(err error) {
	if t == nil {
		return
	}
	t.httpRequests.Add(1)
	if err != nil {
		t.httpErrors.Add(1)
	}
}

func (t *Telemetry) RecordTrap(accepted bool) {
	if t == nil {
		return
	}
	if accepted {
		t.trapReceived.Add(1)
	} else {
		t.trapIgnored.Add(1)
	}
}

func (t *Telemetry) RecordSyslog(dropped bool) {
	if t == nil {
		return
	}
	if dropped {
		t.syslogDropped.Add(1)
	} else {
		t.syslogReceived.Add(1)
	}
}

func (t *Telemetry) CheckReady(ctx context.Context) error {
	if t == nil || t.sys == nil {
		return nil
	}
	return t.sys.Ping(ctx)
}

func (t *Telemetry) RenderPrometheus(ctx context.Context) string {
	var b strings.Builder
	dbReady := 1
	var rs RuntimeStats
	if t != nil && t.sys != nil {
		if err := t.sys.Ping(ctx); err != nil {
			dbReady = 0
		} else {
			rs, _ = t.sys.RuntimeStats(ctx)
		}
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	b.WriteString("# HELP hoptrace_up Whether the HopTrace server process is up.\n")
	b.WriteString("# TYPE hoptrace_up gauge\n")
	b.WriteString("hoptrace_up 1\n")

	b.WriteString("# HELP hoptrace_db_ready Whether the primary database connection is healthy.\n")
	b.WriteString("# TYPE hoptrace_db_ready gauge\n")
	fmt.Fprintf(&b, "hoptrace_db_ready %d\n", dbReady)

	b.WriteString("# HELP hoptrace_devices_total Total network devices by status.\n")
	b.WriteString("# TYPE hoptrace_devices_total gauge\n")
	fmt.Fprintf(&b, "hoptrace_devices_total{status=\"online\"} %d\n", rs.DevicesOnline)
	fmt.Fprintf(&b, "hoptrace_devices_total{status=\"offline\"} %d\n", rs.DevicesOffline)
	fmt.Fprintf(&b, "hoptrace_devices_total{status=\"unmanaged\"} %d\n", rs.DevicesUnmanaged)

	b.WriteString("# HELP hoptrace_endpoints_total Total access endpoints by status.\n")
	b.WriteString("# TYPE hoptrace_endpoints_total gauge\n")
	fmt.Fprintf(&b, "hoptrace_endpoints_total{status=\"online\"} %d\n", rs.EndpointsOnline)
	fmt.Fprintf(&b, "hoptrace_endpoints_total{status=\"offline\"} %d\n", rs.EndpointsOffline)

	b.WriteString("# HELP hoptrace_alerts_open_total Currently open or acknowledged alerts.\n")
	b.WriteString("# TYPE hoptrace_alerts_open_total gauge\n")
	fmt.Fprintf(&b, "hoptrace_alerts_open_total %d\n", rs.AlertsOpen)

	b.WriteString("# HELP hoptrace_agents_online_total Connected remote hoptrace-agent instances.\n")
	b.WriteString("# TYPE hoptrace_agents_online_total gauge\n")
	fmt.Fprintf(&b, "hoptrace_agents_online_total %d\n", rs.AgentsOnline)

	b.WriteString("# HELP hoptrace_devices_avg_ping_ms Average ICMP RTT across online devices.\n")
	b.WriteString("# TYPE hoptrace_devices_avg_ping_ms gauge\n")
	fmt.Fprintf(&b, "hoptrace_devices_avg_ping_ms %.2f\n", rs.DevicesAvgPingMs)

	var cycles, polled, pollErrs, lastDurMs, lastAt, httpReq, httpErr, trapOk, trapIgn, sysOk, sysDrop int64
	if t != nil {
		cycles = t.pollCycles.Load()
		polled = t.pollDevices.Load()
		pollErrs = t.pollErrors.Load()
		lastDurMs = t.pollLastDurMs.Load()
		lastAt = t.pollLastAtUnix.Load()
		httpReq = t.httpRequests.Load()
		httpErr = t.httpErrors.Load()
		trapOk = t.trapReceived.Load()
		trapIgn = t.trapIgnored.Load()
		sysOk = t.syslogReceived.Load()
		sysDrop = t.syslogDropped.Load()
	}

	b.WriteString("# HELP hoptrace_poll_cycles_total Total background poller cycles executed.\n")
	b.WriteString("# TYPE hoptrace_poll_cycles_total counter\n")
	fmt.Fprintf(&b, "hoptrace_poll_cycles_total %d\n", cycles)

	b.WriteString("# HELP hoptrace_poll_devices_total Total devices polled across cycles.\n")
	b.WriteString("# TYPE hoptrace_poll_devices_total counter\n")
	fmt.Fprintf(&b, "hoptrace_poll_devices_total %d\n", polled)

	b.WriteString("# HELP hoptrace_poll_errors_total Total failed poller cycles.\n")
	b.WriteString("# TYPE hoptrace_poll_errors_total counter\n")
	fmt.Fprintf(&b, "hoptrace_poll_errors_total %d\n", pollErrs)

	b.WriteString("# HELP hoptrace_poll_last_duration_seconds Duration of the most recent poll cycle in seconds.\n")
	b.WriteString("# TYPE hoptrace_poll_last_duration_seconds gauge\n")
	fmt.Fprintf(&b, "hoptrace_poll_last_duration_seconds %.3f\n", float64(lastDurMs)/1000.0)

	b.WriteString("# HELP hoptrace_poll_last_timestamp_seconds Unix timestamp of the most recent poll cycle.\n")
	b.WriteString("# TYPE hoptrace_poll_last_timestamp_seconds gauge\n")
	fmt.Fprintf(&b, "hoptrace_poll_last_timestamp_seconds %d\n", lastAt)

	b.WriteString("# HELP hoptrace_http_requests_total Total RPC/HTTP requests handled.\n")
	b.WriteString("# TYPE hoptrace_http_requests_total counter\n")
	fmt.Fprintf(&b, "hoptrace_http_requests_total %d\n", httpReq)

	b.WriteString("# HELP hoptrace_http_errors_total Total failed RPC/HTTP requests.\n")
	b.WriteString("# TYPE hoptrace_http_errors_total counter\n")
	fmt.Fprintf(&b, "hoptrace_http_errors_total %d\n", httpErr)

	b.WriteString("# HELP hoptrace_trap_events_total Total SNMP traps processed by disposition.\n")
	b.WriteString("# TYPE hoptrace_trap_events_total counter\n")
	fmt.Fprintf(&b, "hoptrace_trap_events_total{disposition=\"accepted\"} %d\n", trapOk)
	fmt.Fprintf(&b, "hoptrace_trap_events_total{disposition=\"ignored\"} %d\n", trapIgn)

	b.WriteString("# HELP hoptrace_syslog_events_total Total Syslog datagrams received or dropped.\n")
	b.WriteString("# TYPE hoptrace_syslog_events_total counter\n")
	fmt.Fprintf(&b, "hoptrace_syslog_events_total{disposition=\"accepted\"} %d\n", sysOk)
	fmt.Fprintf(&b, "hoptrace_syslog_events_total{disposition=\"dropped\"} %d\n", sysDrop)

	b.WriteString("# HELP hoptrace_goroutines Number of active Go goroutines.\n")
	b.WriteString("# TYPE hoptrace_goroutines gauge\n")
	fmt.Fprintf(&b, "hoptrace_goroutines %d\n", runtime.NumGoroutine())

	b.WriteString("# HELP hoptrace_heap_alloc_bytes Bytes of allocated heap objects.\n")
	b.WriteString("# TYPE hoptrace_heap_alloc_bytes gauge\n")
	fmt.Fprintf(&b, "hoptrace_heap_alloc_bytes %d\n", mem.HeapAlloc)

	return b.String()
}

func (t *Telemetry) pushRemoteSummary() {
	if t == nil || t.remoteWriteURL == "" || t.sys == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rs, err := t.sys.RuntimeStats(ctx)
	if err != nil {
		return
	}
	payload, err := json.Marshal(map[string]any{
		"timestamp":   time.Now().Unix(),
		"stats":       rs,
		"poll_cycles": t.pollCycles.Load(),
	})
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.remoteWriteURL, bytes.NewReader(payload))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err == nil && resp != nil {
		_ = resp.Body.Close()
	}
}
