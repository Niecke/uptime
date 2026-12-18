package poller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"niecke-it.de/uptime/internal/db"
	models "niecke-it.de/uptime/internal/models"
	"niecke-it.de/uptime/internal/sse"
)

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
		RunChecks(cfg, database, endpointIDs, broadcaster, client)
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
