// Package poller runs the checks periodically and records their results.
package poller

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"niecke-it.de/uptime/internal/checker"
	"niecke-it.de/uptime/internal/db"
	models "niecke-it.de/uptime/internal/models"
	"niecke-it.de/uptime/internal/sse"
)

// Run checks all endpoints once and then on every interval tick. It does not return.
func Run(cfg models.Config, database *sql.DB, endpointIDs map[string]int64, broadcaster sse.Broadcaster, httpClient *http.Client) {
	ticker := time.NewTicker(time.Duration(cfg.Global.IntervalSeconds) * time.Second)
	defer ticker.Stop()

	RunChecks(cfg, database, endpointIDs, broadcaster, httpClient)

	lastRefresh := time.Now()
	for range ticker.C {
		lastRefresh = checker.RefreshConnections(httpClient, lastRefresh, time.Now())
		RunChecks(cfg, database, endpointIDs, broadcaster, httpClient)
	}
}

// RunChecks checks every endpoint once, stores the results, and broadcasts them.
func RunChecks(cfg models.Config, database *sql.DB, endpointIDs map[string]int64, broadcaster sse.Broadcaster, httpClient *http.Client) {
	slog.Debug("check run")

	var wg sync.WaitGroup
	data := make(chan models.HealthResult)

	for _, url := range cfg.Endpoints {
		wg.Go(func() {
			checker.Check(url, data, httpClient, cfg.Global.CapturedHeaders)
		})
	}

	go func() {
		wg.Wait()
		close(data)
	}()

	for msg := range data {
		if err := db.InsertCheckResult(database, endpointIDs[msg.URL], msg); err != nil {
			slog.Error("Failed to store result", "url", msg.URL, "error", err)
		}
		// nil keeps the last recorded expiry, e.g. when the TLS handshake failed
		if msg.CertExpiresAt != nil {
			if err := db.UpdateCertExpiry(database, endpointIDs[msg.URL], *msg.CertExpiresAt); err != nil {
				slog.Error("Failed to store certificate expiry", "url", msg.URL, "error", err)
			}
		}

		errMsg := ""
		if msg.Err != nil {
			errMsg = msg.Err.Error()
		}
		event := models.SSEEvent{
			URL:           msg.URL,
			StatusCode:    msg.StatusCode,
			DurationMs:    msg.Duration.Milliseconds(),
			Error:         errMsg,
			CertExpiresAt: msg.CertExpiresAt,
		}
		b, err := json.Marshal(event)
		if err != nil {
			slog.Error("Erro while JSON proccesing", "err", err)
		}

		broadcaster.Broadcast <- string(b)

		if msg.Err != nil {
			slog.Info("result processed", "url", msg.URL, "error", msg.Err, "status_code", msg.StatusCode, "duration", msg.Duration)
		} else {
			slog.Info("result processed", "url", msg.URL, "status_code", msg.StatusCode, "duration", msg.Duration)
		}
	}

}
