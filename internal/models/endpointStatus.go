package models

import (
	"errors"
	"time"
)

var ErrNotFound = errors.New("not found")

type EndpointStatus struct {
	ID               int64      `json:"id"`
	URL              string     `json:"url"`
	StatusCode       int        `json:"status_code"`
	CheckedAt        time.Time  `json:"checked_at"`
	Duration         int64      `json:"duration_ms"`
	UptimePercentage float32    `json:"uptime"`
	CertExpiresAt    *time.Time `json:"cert_expires_at,omitempty"`
	UptimeDays       int        `json:"uptime_days"` // window the uptime is computed over
}

type EndpointHistoryBucket struct {
	Hour        string `json:"hour" example:"2026-08-17T17"`
	Total       int    `json:"total"`
	Failures    int    `json:"failures"`
	AvgDuration int64  `json:"avg_duration_ms"`
}

type EndpointHistory struct {
	ID           int64                   `json:"id"`
	URL          string                  `json:"url"`
	LookbackDays int                     `json:"lookback_days"`
	History      []EndpointHistoryBucket `json:"history"`
}
