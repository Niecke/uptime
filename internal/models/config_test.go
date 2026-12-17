package models

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestRedactAlertingsLog(t *testing.T) {
	address := "https://hooks.slack.com/services/XXX/YYY/ZZZ"
	alertings := []AlertingConfig{{Type: "slack", Threshold: 3, Address: address}}

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	logger.Debug("alerting config", "config", RedactAlertings(alertings))

	out := buf.String()
	if strings.Contains(out, "XXX/YYY/ZZZ") {
		t.Errorf("log contains the webhook path: %s", out)
	}
	want := `"config":[{"Type":"slack","Threshold":3,"Address":"https://hooks.slack.com/***"}]`
	if !strings.Contains(out, want) {
		t.Errorf("log should contain %s, got: %s", want, out)
	}
	if alertings[0].Address != address {
		t.Errorf("original address was modified: %q", alertings[0].Address)
	}
}
