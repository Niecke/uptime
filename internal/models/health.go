package models

import "time"

type HealthResult struct {
	URL           string            `json:"url"`
	StatusCode    int               `json:"status_code"`
	Duration      time.Duration     `json:"duration_ms"`
	Headers       map[string]string `json:"headers,omitempty"`
	Err           error             `json:"err,omitempty"`
	CertExpiresAt *time.Time        `json:"cert_expires_at,omitempty"`
}
