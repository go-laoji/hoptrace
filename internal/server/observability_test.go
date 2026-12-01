package server

import (
	"context"
	"errors"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hoptrace/internal/biz"
)

type fakeSysRepo struct {
	err error
}

func (f *fakeSysRepo) Ping(context.Context) error {
	return f.err
}

func (f *fakeSysRepo) RuntimeStats(context.Context) (biz.RuntimeStats, error) {
	return biz.RuntimeStats{
		DevicesOnline:   12,
		DevicesOffline:  1,
		EndpointsOnline: 180,
		AlertsOpen:      3,
		AgentsOnline:    2,
	}, nil
}

func (f *fakeSysRepo) PruneHistory(context.Context, biz.PruneOptions) (int64, error) {
	return 0, nil
}

func (f *fakeSysRepo) LatestScheduledBackupAt(context.Context) (time.Time, error) {
	return time.Time{}, nil
}

func TestObservabilityHandlersAndSPABypass(t *testing.T) {
	sys := &fakeSysRepo{}
	tel := biz.NewTelemetry(nil, sys)
	tel.RecordPoll(12, 250*time.Millisecond, nil)
	tel.RecordHTTP(nil)
	tel.RecordTrap(true)
	tel.RecordSyslog(false)

	rec := httptest.NewRecorder()
	healthzHandler().ServeHTTP(rec, httptest.NewRequest(nethttp.MethodGet, "/healthz", nil))
	if rec.Code != nethttp.StatusOK || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("unexpected healthz response: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	readyzHandler(tel).ServeHTTP(rec, httptest.NewRequest(nethttp.MethodGet, "/readyz", nil))
	if rec.Code != nethttp.StatusOK {
		t.Fatalf("expected readyz 200, got %d", rec.Code)
	}

	sys.err = errors.New("db down")
	rec = httptest.NewRecorder()
	readyzHandler(tel).ServeHTTP(rec, httptest.NewRequest(nethttp.MethodGet, "/readyz", nil))
	if rec.Code != nethttp.StatusServiceUnavailable {
		t.Fatalf("expected readyz 503 when db down, got %d", rec.Code)
	}
	sys.err = nil

	rec = httptest.NewRecorder()
	metricsHandler(tel).ServeHTTP(rec, httptest.NewRequest(nethttp.MethodGet, "/metrics", nil))
	body := rec.Body.String()
	for _, want := range []string{
		"hoptrace_up 1",
		"hoptrace_db_ready 1",
		`hoptrace_devices_total{status="online"} 12`,
		"hoptrace_agents_online_total 2",
		"hoptrace_poll_cycles_total 1",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics body missing %q:\n%s", want, body)
		}
	}

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>spa</html>"), 0o644)
	spa := spaHandler(dir)
	for _, reserved := range []string{"/healthz", "/readyz", "/metrics", "/api/v1/unknown"} {
		r := httptest.NewRecorder()
		spa.ServeHTTP(r, httptest.NewRequest(nethttp.MethodGet, reserved, nil))
		if r.Code != nethttp.StatusNotFound {
			t.Fatalf("spaHandler hijacked %s with status %d", reserved, r.Code)
		}
	}
}
