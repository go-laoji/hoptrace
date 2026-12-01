package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAgentConfigYAMLAndEnvOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent-config.yaml")
	content := `
server:
  addr: 10.0.0.10:9000
  tls: true
  token: yaml-tok
agent:
  interval: 12s
  concurrency: 16
  log_level: debug
  log_format: json
collector:
  simulate: true
  timeout: 4s
  retries: 2
  max_repetitions: 30
  device_qps: 40
syslog:
  listen_addr: 0.0.0.0:1514
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadAgentConfig(path, true)
	if err != nil {
		t.Fatalf("loadAgentConfig: %v", err)
	}
	if cfg.Server.Addr != "10.0.0.10:9000" || !cfg.Server.TLS || cfg.Server.Token != "yaml-tok" {
		t.Fatalf("unexpected server cfg: %+v", cfg.Server)
	}
	if cfg.Agent.Concurrency != 16 || cfg.Agent.Interval != "12s" || cfg.Syslog.ListenAddr != "0.0.0.0:1514" {
		t.Fatalf("unexpected agent/syslog cfg: %+v %+v", cfg.Agent, cfg.Syslog)
	}

	t.Setenv("HOPTRACE_AGENT_TOKEN", "env-tok")
	cfg2, err := loadAgentConfig(path, true)
	if err != nil {
		t.Fatalf("loadAgentConfig env: %v", err)
	}
	if cfg2.Server.Token != "env-tok" {
		t.Fatalf("expected env override, got %q", cfg2.Server.Token)
	}
}
