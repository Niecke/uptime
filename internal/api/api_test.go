package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"niecke-it.de/uptime/internal/db"
	"niecke-it.de/uptime/internal/models"
	"niecke-it.de/uptime/internal/sse"
)

func TestListEndpoint(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/endpoints", nil)
	w := httptest.NewRecorder()

	h := newTestHandler()
	h.listEndpoints(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestHistoryEndpoint(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/endpoints/999/history", nil)
	w := httptest.NewRecorder()

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("endpointId", "999")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	h := newTestHandler()
	h.historyEndpoint(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestHistoryEndpointExists(t *testing.T) {
	h := newTestHandler()
	url := "https://test.local"

	endpointId, err := db.InsertEndpoint(h.database, url)
	if err != nil {
		t.Errorf("error while inserting endpoint")
		return
	}

	hr := models.HealthResult{URL: url, StatusCode: 200, Duration: 2, Err: nil}
	if err := db.InsertCheckResult(h.database, endpointId, hr); err != nil {
		t.Errorf("error while inserting HealthResult")
	}

	// check that the endpoint returns a history object
	req := httptest.NewRequest(http.MethodGet, "/endpoints/999/history", nil)
	w := httptest.NewRecorder()

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("endpointId", strconv.Itoa(int(endpointId)))
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	h.historyEndpoint(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	response := models.EndpointHistory{}
	s := fmt.Sprintf("%v", w.Body)
	if err := json.Unmarshal([]byte(s), &response); err != nil {
		t.Errorf("error parsing result")
	}

	if len(response.History) != 1 {
		t.Errorf("expected 1 history entry, got %d", len(response.History))
	}
}

func TestListEndpointCertExpiry(t *testing.T) {
	h := newTestHandler()

	withCert, err := db.InsertEndpoint(h.database, "https://test.local")
	if err != nil {
		t.Fatalf("InsertEndpoint: %v", err)
	}
	if _, err := db.InsertEndpoint(h.database, "http://test.local"); err != nil {
		t.Fatalf("InsertEndpoint: %v", err)
	}
	expiresAt := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := db.UpdateCertExpiry(h.database, withCert, expiresAt); err != nil {
		t.Fatalf("UpdateCertExpiry: %v", err)
	}

	w := httptest.NewRecorder()
	h.listEndpoints(w, httptest.NewRequest(http.MethodGet, "/endpoints", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var response []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("error parsing result: %v", err)
	}
	if len(response) != 2 {
		t.Fatalf("expected 2 endpoints, got %d", len(response))
	}
	if got := response[0]["cert_expires_at"]; got != "2027-01-02T03:04:05Z" {
		t.Errorf("cert_expires_at = %v, want 2027-01-02T03:04:05Z", got)
	}
	if got, ok := response[1]["cert_expires_at"]; ok {
		t.Errorf("cert_expires_at should be omitted, got %v", got)
	}
}

func newTestHandler() APIHandler {
	database := db.SetupDatabaseWithPath(":memory:")
	b := sse.NewBroadcaster()
	return APIHandler{database: database, broadcaster: b}
}

func TestRobotsTxt(t *testing.T) {
	t.Setenv("DEV", "")
	h := newTestHandler()
	w := httptest.NewRecorder()
	newRouter(&h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/robots.txt", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("expected text/plain content type, got %q", ct)
	}
	body := w.Body.String()
	if body != "User-agent: *\nDisallow:\n" {
		t.Errorf("unexpected robots.txt body %q", body)
	}
	if strings.Contains(body, "Disallow: /") {
		t.Errorf("robots.txt must not block crawling, got %q", body)
	}
}

func TestIndexHasRobotsMeta(t *testing.T) {
	t.Setenv("DEV", "")
	h := newTestHandler()
	w := httptest.NewRecorder()
	newRouter(&h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `<meta name="robots" content="noindex, nofollow">`) {
		t.Error("index.html is missing the robots meta tag")
	}
}

// Browsers refuse module scripts with a wrong MIME type, so every JS file of
// the dashboard must be served as JavaScript.
func TestWebModulesServed(t *testing.T) {
	t.Setenv("DEV", "")
	var paths []string
	err := fs.WalkDir(webFiles, "web", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".js") {
			paths = append(paths, "/"+strings.TrimPrefix(p, "web/"))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) < 2 {
		t.Fatalf("expected index.js and modules under js/, found %v", paths)
	}
	h := newTestHandler()
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			w := httptest.NewRecorder()
			newRouter(&h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
			if w.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", w.Code)
			}
			if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
				t.Errorf("expected a javascript content type, got %q", ct)
			}
		})
	}
}

func TestEventsSendsHeadersImmediately(t *testing.T) {
	h := newTestHandler()
	srv := httptest.NewServer(newRouter(&h))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("expected headers before any event, got %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Errorf("expected text/event-stream content type, got %q", ct)
	}
}

func TestEventsSendsKeepAlivePing(t *testing.T) {
	old := sseKeepAlive
	sseKeepAlive = 50 * time.Millisecond
	t.Cleanup(func() { sseKeepAlive = old })

	h := newTestHandler()
	srv := httptest.NewServer(newRouter(&h))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	r := bufio.NewReader(resp.Body)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("no keep-alive ping received: %v", err)
		}
		if line == ": ping\n" {
			return
		}
	}
}

func TestListEndpointsReturnsJSON(t *testing.T) {
	t.Setenv("DEV", "")
	h := newTestHandler()
	if _, err := db.InsertEndpoint(h.database, "https://json.local"); err != nil {
		t.Fatalf("InsertEndpoint: %v", err)
	}

	w := httptest.NewRecorder()
	newRouter(&h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/endpoints", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected application/json content type, got %q", ct)
	}
	var response []models.EndpointStatus
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("error parsing result: %v", err)
	}
	if len(response) != 1 {
		t.Fatalf("expected 1 endpoint, got %d", len(response))
	}
	if response[0].URL != "https://json.local" {
		t.Errorf("url = %q, want https://json.local", response[0].URL)
	}
	if response[0].UptimeDays != h.config.Global.RetentionDays {
		t.Errorf("uptime_days = %d, want %d", response[0].UptimeDays, h.config.Global.RetentionDays)
	}
}

func TestHistoryEndpointInvalidID(t *testing.T) {
	t.Setenv("DEV", "")
	h := newTestHandler()

	w := httptest.NewRecorder()
	newRouter(&h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/endpoints/abc/history", nil))

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestHistoryEndpointWithData(t *testing.T) {
	t.Setenv("DEV", "")
	h := newTestHandler()
	url := "https://history.local"
	id, err := db.InsertEndpoint(h.database, url)
	if err != nil {
		t.Fatalf("InsertEndpoint: %v", err)
	}
	hr := models.HealthResult{URL: url, StatusCode: 500, Duration: 120 * time.Millisecond}
	if err := db.InsertCheckResult(h.database, id, hr); err != nil {
		t.Fatalf("InsertCheckResult: %v", err)
	}

	w := httptest.NewRecorder()
	newRouter(&h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/endpoints/"+strconv.FormatInt(id, 10)+"/history", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected application/json content type, got %q", ct)
	}
	var response models.EndpointHistory
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("error parsing result: %v", err)
	}
	if response.ID != id || response.URL != url {
		t.Errorf("got id %d url %q, want %d %q", response.ID, response.URL, id, url)
	}
	if response.LookbackDays != db.HistoryLookbackDays {
		t.Errorf("lookback_days = %d, want %d", response.LookbackDays, db.HistoryLookbackDays)
	}
	if len(response.History) != 1 {
		t.Fatalf("expected 1 bucket, got %d", len(response.History))
	}
	b := response.History[0]
	if b.Total != 1 || b.Failures != 1 || b.AvgDuration != 120 {
		t.Errorf("bucket = %+v, want total 1, failures 1, avg 120", b)
	}
}

func TestSwaggerDocJSON(t *testing.T) {
	t.Setenv("DEV", "")
	h := newTestHandler()
	w := httptest.NewRecorder()
	newRouter(&h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/swagger/doc.json", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var spec struct {
		Paths map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &spec); err != nil {
		t.Fatalf("spec is not valid JSON: %v", err)
	}
	for _, p := range []string{"/endpoints", "/endpoints/{endpointId}/history", "/events", "/version"} {
		if _, ok := spec.Paths[p]; !ok {
			t.Errorf("spec is missing path %q", p)
		}
	}
}

func TestSwaggerUI(t *testing.T) {
	t.Setenv("DEV", "")
	h := newTestHandler()
	w := httptest.NewRecorder()
	newRouter(&h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("expected text/html content type, got %q", ct)
	}
}

func TestVersion(t *testing.T) {
	t.Setenv("DEV", "")
	h := newTestHandler()
	w := httptest.NewRecorder()
	newRouter(&h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/version", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	for _, k := range []string{"version", "git_hash"} {
		if _, ok := got[k]; !ok {
			t.Errorf("missing key %q", k)
		}
	}
}
