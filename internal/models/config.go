package models

import "niecke-it.de/uptime/internal/logging"

type Config struct {
	Global    GlobalConfig     `yaml:"global"`
	Alertings []AlertingConfig `yaml:"alerting"`
	Endpoints []string         `yaml:"endpoints"`
}

type GlobalConfig struct {
	TimeoutSeconds  int    `yaml:"timeout_seconds"`
	IntervalSeconds int    `yaml:"interval_seconds"`
	LogLevel        string `yaml:"log_level"`
	RetentionDays   int    `yaml:"retention_days"`
	TracingLog      bool   `yaml:"tracing_log"`
	// CapturedHeaders are the response headers stored with each check result.
	// nil (key absent) is replaced by the default list when loading.
	CapturedHeaders []string `yaml:"captured_headers"`
}

type AlertingConfig struct {
	Type      string `yaml:"type"`
	Threshold uint8  `yaml:"threshold"`
	Address   string `yaml:"address"`
}

// Redacted returns a copy of a that is safe to log.
func (a AlertingConfig) Redacted() AlertingConfig {
	a.Address = logging.RedactURL(a.Address)
	return a
}

// RedactAlertings returns a redacted copy of in. It is needed for logging the
// slice, as slog does not call LogValue on the elements of a slice.
func RedactAlertings(in []AlertingConfig) []AlertingConfig {
	out := make([]AlertingConfig, len(in))
	for i, a := range in {
		out[i] = a.Redacted()
	}
	return out
}
