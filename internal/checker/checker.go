// Package checker performs the HTTP check of a single endpoint.
package checker

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	models "niecke-it.de/uptime/internal/models"
)

// NewHTTPClient returns the client used for all checks, with the given request
// timeout in seconds.
func NewHTTPClient(timeoutSeconds int) *http.Client {
	return &http.Client{
		Timeout: time.Duration(timeoutSeconds) * time.Second,
		Transport: &http.Transport{
			IdleConnTimeout:     90 * time.Second,
			TLSHandshakeTimeout: 10 * time.Second,
		},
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

// RefreshConnections closes the idle connections once per certRefreshInterval
// and returns when it last did. A reused connection keeps the certificate of its
// original handshake, so a renewed certificate would otherwise go unnoticed.
func RefreshConnections(httpClient *http.Client, last, now time.Time) time.Time {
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

// Check GETs url and sends the result on data.
func Check(url string, data chan<- models.HealthResult, httpClient *http.Client) {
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
