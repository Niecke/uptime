package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeConfig writes content to config.yml in dir and returns its path.
func writeConfig(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "config.yml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func TestLoadConfigValid(t *testing.T) {
	path := writeConfig(t, t.TempDir(), `
global:
  timeout_seconds: 7
  interval_seconds: 45
  log_level: debug
  retention_days: 14
  tracing_log: true

alerting:
  - type: slack
    threshold: 5
    address: https://hooks.example/services/AAA/BBB/CCC

endpoints:
  - https://one.example
  - http://two.example
`)

	conf, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	g := conf.Global
	if g.TimeoutSeconds != 7 || g.IntervalSeconds != 45 || g.LogLevel != "debug" || g.RetentionDays != 14 || !g.TracingLog {
		t.Errorf("global = %+v, want timeout 7, interval 45, log_level debug, retention 14, tracing_log true", g)
	}
	if len(conf.Alertings) != 1 {
		t.Fatalf("got %d alertings, want 1", len(conf.Alertings))
	}
	a := conf.Alertings[0]
	if a.Type != "slack" || a.Threshold != 5 || a.Address != "https://hooks.example/services/AAA/BBB/CCC" {
		t.Errorf("alerting = %+v, want slack, threshold 5, the configured address", a)
	}
	if len(conf.Endpoints) != 2 || conf.Endpoints[0] != "https://one.example" || conf.Endpoints[1] != "http://two.example" {
		t.Errorf("endpoints = %v, want the two configured URLs", conf.Endpoints)
	}
}

func TestLoadConfigMissing(t *testing.T) {
	if _, err := LoadConfig(filepath.Join(t.TempDir(), "does-not-exist.yml")); err == nil {
		t.Error("LoadConfig of a missing file: want error, got nil")
	}
}

func TestLoadConfigEmpty(t *testing.T) {
	path := writeConfig(t, t.TempDir(), "global:\n  interval_seconds: 30\n")

	_, err := LoadConfig(path)
	if err == nil || !strings.Contains(err.Error(), "no endpoints") {
		t.Errorf("error = %v, want it to contain \"no endpoints\"", err)
	}
}

func TestLoadConfigMissingInterval(t *testing.T) {
	path := writeConfig(t, t.TempDir(), "endpoints:\n  - https://one.example\n")

	_, err := LoadConfig(path)
	if err == nil || !strings.Contains(err.Error(), "interval_seconds") {
		t.Errorf("error = %v, want it to contain \"interval_seconds\"", err)
	}
}

// With an empty path LoadConfig looks for ./config.yml first. This cannot
// prove the order against /config.yml and /data/config.yml: a test must not
// write there.
func TestLoadConfigDefaultPath(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "global:\n  interval_seconds: 30\nendpoints:\n  - https://default-path.example\n")
	t.Chdir(dir)

	conf, err := LoadConfig("")
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if len(conf.Endpoints) != 1 || conf.Endpoints[0] != "https://default-path.example" {
		t.Errorf("endpoints = %v, want [https://default-path.example]", conf.Endpoints)
	}
}

const capturedHeadersBase = `
global:
  timeout_seconds: 1
  interval_seconds: 30
`

const capturedHeadersEndpoints = `
endpoints:
  - https://one.example
`

func TestLoadConfigCapturedHeadersDefault(t *testing.T) {
	conf, err := LoadConfig(writeConfig(t, t.TempDir(), capturedHeadersBase+capturedHeadersEndpoints))
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	want := []string{"cf-cache-status", "cf-ray", "server-timing", "age", "server"}
	if !slices.Equal(conf.Global.CapturedHeaders, want) {
		t.Errorf("CapturedHeaders = %v, want %v", conf.Global.CapturedHeaders, want)
	}
}

func TestLoadConfigCapturedHeadersCustom(t *testing.T) {
	conf, err := LoadConfig(writeConfig(t, t.TempDir(), capturedHeadersBase+`  captured_headers: ["X-Cache", " x-cache ", "", "Age"]
`+capturedHeadersEndpoints))
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	want := []string{"x-cache", "age"}
	if !slices.Equal(conf.Global.CapturedHeaders, want) {
		t.Errorf("CapturedHeaders = %v, want %v", conf.Global.CapturedHeaders, want)
	}
}

func TestLoadConfigCapturedHeadersEmpty(t *testing.T) {
	conf, err := LoadConfig(writeConfig(t, t.TempDir(), capturedHeadersBase+`  captured_headers: []
`+capturedHeadersEndpoints))
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if conf.Global.CapturedHeaders == nil || len(conf.Global.CapturedHeaders) != 0 {
		t.Errorf("CapturedHeaders = %#v, want non-nil empty", conf.Global.CapturedHeaders)
	}
}
