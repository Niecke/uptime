package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"niecke-it.de/uptime/internal/alerting"
	"niecke-it.de/uptime/internal/api"
	"niecke-it.de/uptime/internal/config"
	"niecke-it.de/uptime/internal/db"
	"niecke-it.de/uptime/internal/logging"
	models "niecke-it.de/uptime/internal/models"
	"niecke-it.de/uptime/internal/sse"
)

func main() {
	slog.SetDefault(logging.New("info"))
	slog.Info("Starting the uptime checker...")

	configPtr := flag.String("config", "", "The path of the config file.")
	flag.Parse()
	cfg, err := config.LoadConfig(*configPtr)
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	// logging can be fully setup once the config is loaded
	slog.SetDefault(logging.New(cfg.Global.LogLevel))

	broadcaster := sse.NewBroadcaster()
	go broadcaster.Run()

	// setup the notification if any alert is defined
	if cfg.Alertings != nil {
		slog.Debug("alerting config", "config", models.RedactAlertings(cfg.Alertings))
		// TODO: setup alerting
		go alerting.SetupNotifier(broadcaster, cfg)
	} else {
		slog.Info("No alerts defined, skipping alerting setup.")
	}

	database := db.SetupDatabase()
	go db.CompactDatabase(database, cfg.Global.RetentionDays)

	// setup http client
	httpClient := &http.Client{
		Timeout: time.Duration(cfg.Global.TimeoutSeconds) * time.Second,
		Transport: &http.Transport{
			IdleConnTimeout:     90 * time.Second,
			TLSHandshakeTimeout: 10 * time.Second,
		},
	}

	go api.SetupAPI(database, broadcaster, cfg)

	endpointIDs := map[string]int64{}

	for _, url := range cfg.Endpoints {
		id, err := db.InsertEndpoint(database, url)
		if err != nil {
			slog.Error("URL could not be stored in the db and will be skipped.", "url", url)
		}
		endpointIDs[url] = id
	}

	ticker := time.NewTicker(time.Duration(cfg.Global.IntervalSeconds) * time.Second)
	defer ticker.Stop()

	runChecks(cfg, database, endpointIDs, broadcaster, httpClient)

	lastRefresh := time.Now()
	for range ticker.C {
		lastRefresh = refreshConnections(httpClient, lastRefresh, time.Now())
		runChecks(cfg, database, endpointIDs, broadcaster, httpClient)
	}
}

var capturedHeaders = []string{
	"cf-cache-status",
	"cf-ray",
	"server-timing",
	"age",
	"server",
}

func extractHeaders(h http.Header) (map[string]string, error) {
	captured := make(map[string]string, len(capturedHeaders))
	if h == nil {
		return captured, nil
	}
	for _, name := range capturedHeaders {
		if v := h.Get(name); v != "" {
			captured[strings.ToLower(name)] = v
		}
	}
	if len(captured) == 0 {
		return captured, nil
	}

	return captured, nil
}

// certRefreshInterval is how long kept-alive connections are reused before the
// next check run has to handshake again.
const certRefreshInterval = time.Hour

// refreshConnections closes the idle connections once per certRefreshInterval
// and returns when it last did. A reused connection keeps the certificate of its
// original handshake, so a renewed certificate would otherwise go unnoticed.
func refreshConnections(httpClient *http.Client, last, now time.Time) time.Time {
	if now.Sub(last) < certRefreshInterval {
		return last
	}
	httpClient.CloseIdleConnections()
	return now
}

// certExpiry returns when the server's leaf certificate expires, or nil if the
// response did not come over TLS.
func certExpiry(resp *http.Response) *time.Time {
	if resp == nil || resp.TLS == nil || len(resp.TLS.PeerCertificates) == 0 {
		return nil
	}
	t := resp.TLS.PeerCertificates[0].NotAfter.UTC()
	return &t
}

func runChecks(cfg models.Config, database *sql.DB, endpointIDs map[string]int64, broadcaster sse.Broadcaster, httpClient *http.Client) {
	slog.Debug("check run")

	var wg sync.WaitGroup
	data := make(chan models.HealthResult)

	for _, url := range cfg.Endpoints {
		wg.Go(func() {
			runGet(url, data, httpClient)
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

func runGet(url string, data chan models.HealthResult, httpClient *http.Client) {
	start := time.Now()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		data <- models.HealthResult{URL: url, StatusCode: -1, Duration: time.Since(start), Err: err}
		return
	}

	resp, err := httpClient.Do(req)
	d := time.Since(start)

	headersJSON := map[string]string{}
	var hErr error
	if resp != nil {
		headersJSON, hErr = extractHeaders(resp.Header)
		if hErr != nil {
			slog.Error("header extraction failed", "url", url, "error", hErr)
		} else {
			slog.Debug("header extracted", "url", url, "header", headersJSON)
		}
	}

	if err != nil {
		data <- models.HealthResult{URL: url, StatusCode: 0, Duration: d, Headers: headersJSON, Err: err}
		return
	}

	defer func() {
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}()

	// resp.TLS describes the last hop: an http:// endpoint that redirects to
	// https must not get a certificate expiry
	var expiresAt *time.Time
	if req.URL.Scheme == "https" {
		expiresAt = certExpiry(resp)
	}

	data <- models.HealthResult{URL: url, StatusCode: resp.StatusCode, Duration: d, Headers: headersJSON, Err: nil, CertExpiresAt: expiresAt}
}
