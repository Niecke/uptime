package logging

import "testing"

func TestRedactURL(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"webhook", "https://hooks.slack.com/services/XXX/YYY/ZZZ", "https://hooks.slack.com/***"},
		{"userinfo", "https://user:pass@host/x", "https://host/***"},
		{"query", "https://host?token=secret", "https://host/***"},
		{"fragment", "https://host#secret", "https://host/***"},
		{"host only", "https://host", "https://host"},
		{"no scheme", "hooks.slack.com/services/XXX/YYY/ZZZ", "***"},
		{"empty", "", ""},
		{"unparsable", "http://[::1/secret", "***"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RedactURL(tt.raw); got != tt.want {
				t.Errorf("RedactURL(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}
