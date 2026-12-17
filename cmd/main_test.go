package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"niecke-it.de/uptime/internal/db"
	models "niecke-it.de/uptime/internal/models"
	"niecke-it.de/uptime/internal/sse"
)

func TestCertExpiryWithoutTLS(t *testing.T) {
	if got := certExpiry(&http.Response{}); got != nil {
		t.Errorf("certExpiry = %v, want nil", got)
	}
}

func TestCertExpiryTLS(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer ts.Close()

	resp, err := ts.Client().Get(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	got := certExpiry(resp)
	if got == nil {
		t.Fatal("certExpiry = nil, want a value")
	}
	if want := ts.Certificate().NotAfter.UTC(); !got.Equal(want) {
		t.Errorf("certExpiry = %v, want %v", got, want)
	}
}

func TestRunGetCertExpiry(t *testing.T) {
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer secure.Close()
	plain := httptest.NewServer(http.RedirectHandler(secure.URL, http.StatusFound))
	defer plain.Close()

	check := func(url string) models.HealthResult {
		data := make(chan models.HealthResult, 1)
		runGet(url, data, secure.Client())
		result := <-data
		if result.Err != nil {
			t.Fatalf("runGet(%s): %v", url, result.Err)
		}
		return result
	}

	if got := check(secure.URL).CertExpiresAt; got == nil {
		t.Error("https endpoint: CertExpiresAt = nil, want a value")
	}
	if got := check(plain.URL).CertExpiresAt; got != nil {
		t.Errorf("http endpoint redirecting to https: CertExpiresAt = %v, want nil", got)
	}
}

func TestRefreshConnectionsForcesNewHandshake(t *testing.T) {
	var connections atomic.Int32
	ts := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	ts.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	ts.StartTLS()
	defer ts.Close()

	client := ts.Client()
	check := func() {
		data := make(chan models.HealthResult, 1)
		runGet(ts.URL, data, client)
		if result := <-data; result.Err != nil {
			t.Fatalf("runGet: %v", result.Err)
		}
	}

	start := time.Now()
	check()

	last := refreshConnections(client, start, start.Add(certRefreshInterval-time.Second))
	check()
	if got := connections.Load(); got != 1 || !last.Equal(start) {
		t.Fatalf("before the interval: %d connections, last = %v, want 1 and %v", got, last, start)
	}

	due := start.Add(certRefreshInterval)
	last = refreshConnections(client, last, due)
	check()
	if got := connections.Load(); got != 2 || !last.Equal(due) {
		t.Errorf("after the interval: %d connections, last = %v, want 2 and %v", got, last, due)
	}
}

func TestRunChecksKeepsCertExpiryOnFailure(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer ts.Close()
	client := ts.Client()
	want := ts.Certificate().NotAfter.UTC()

	database := db.SetupDatabaseWithPath(filepath.Join(t.TempDir(), "t.db"))
	defer database.Close()
	id, err := db.InsertEndpoint(database, ts.URL)
	if err != nil {
		t.Fatal(err)
	}

	cfg := models.Config{Endpoints: []string{ts.URL}}
	endpointIDs := map[string]int64{ts.URL: id}
	// not running: the test reads the Broadcast channel itself
	broadcaster := sse.NewBroadcaster()

	run := func() models.SSEEvent {
		runChecks(cfg, database, endpointIDs, broadcaster, client)
		var event models.SSEEvent
		if err := json.Unmarshal([]byte(<-broadcaster.Broadcast), &event); err != nil {
			t.Fatal(err)
		}
		return event
	}
	assertStored := func() {
		t.Helper()
		endpoints, err := db.ListEndpoints(false, database, 30)
		if err != nil {
			t.Fatal(err)
		}
		if len(endpoints) != 1 || endpoints[0].CertExpiresAt == nil || !endpoints[0].CertExpiresAt.Equal(want) {
			t.Fatalf("endpoints = %+v, want CertExpiresAt %v", endpoints, want)
		}
	}

	event := run()
	if event.CertExpiresAt == nil || !event.CertExpiresAt.Equal(want) {
		t.Errorf("event CertExpiresAt = %v, want %v", event.CertExpiresAt, want)
	}
	assertStored()

	ts.Close()
	event = run()
	if event.Error == "" {
		t.Fatal("check against a closed server succeeded")
	}
	if event.CertExpiresAt != nil {
		t.Errorf("failed check: event CertExpiresAt = %v, want nil", event.CertExpiresAt)
	}
	assertStored()
}
