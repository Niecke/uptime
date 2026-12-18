package db

import (
	"database/sql"
	"reflect"
	"testing"
	"time"

	"niecke-it.de/uptime/internal/models"
)

const hourLayout = "2006-01-02T15"

// insertCheckAt inserts a check with a given timestamp. InsertCheckResult
// always stamps time.Now(), so it cannot place checks in the past.
func insertCheckAt(t *testing.T, database *sql.DB, endpointID int64, at time.Time, status int, durationMs int64) {
	t.Helper()
	_, err := database.Exec(`INSERT INTO check_results (endpoint_id, checked_at, status_code, duration_ms)
		VALUES (?, ?, ?, ?)`, endpointID, at.UTC().Format(checkedAtLayout), status, durationMs)
	if err != nil {
		t.Fatalf("insertCheckAt: %v", err)
	}
}

func TestHistoryEndpoints(t *testing.T) {
	database := newTestDB(t)

	id, err := InsertEndpoint(database, "https://history.example")
	if err != nil {
		t.Fatalf("InsertEndpoint: %v", err)
	}
	other, err := InsertEndpoint(database, "https://other.example")
	if err != nil {
		t.Fatalf("InsertEndpoint: %v", err)
	}

	// history is grouped by hour: a base on a full hour keeps the buckets
	// independent of the minute the test runs in
	base := time.Now().UTC().Truncate(time.Hour).Add(-3 * time.Hour)
	insertCheckAt(t, database, id, base.Add(5*time.Minute), 200, 10)
	insertCheckAt(t, database, id, base.Add(10*time.Minute), 500, 30)
	insertCheckAt(t, database, id, base.Add(65*time.Minute), 0, 50)
	insertCheckAt(t, database, other, base.Add(5*time.Minute), 200, 999)

	got, err := HistoryEndpoints(false, database, id)
	if err != nil {
		t.Fatalf("HistoryEndpoints: %v", err)
	}
	if got.ID != id || got.URL != "https://history.example" {
		t.Errorf("got id %d url %q, want %d %q", got.ID, got.URL, id, "https://history.example")
	}
	if got.LookbackDays != HistoryLookbackDays {
		t.Errorf("LookbackDays = %d, want %d", got.LookbackDays, HistoryLookbackDays)
	}
	want := []models.EndpointHistoryBucket{
		{Hour: base.Format(hourLayout), Total: 2, Failures: 1, AvgDuration: 20},
		{Hour: base.Add(time.Hour).Format(hourLayout), Total: 1, Failures: 1, AvgDuration: 50},
	}
	if !reflect.DeepEqual(got.History, want) {
		t.Errorf("history = %+v, want %+v", got.History, want)
	}
}

func TestHistoryEndpointsEmpty(t *testing.T) {
	database := newTestDB(t)

	id, err := InsertEndpoint(database, "https://empty.example")
	if err != nil {
		t.Fatalf("InsertEndpoint: %v", err)
	}

	got, err := HistoryEndpoints(false, database, id)
	if err != nil {
		t.Fatalf("HistoryEndpoints: %v", err)
	}
	if got.LookbackDays != HistoryLookbackDays {
		t.Errorf("LookbackDays = %d, want %d", got.LookbackDays, HistoryLookbackDays)
	}
	// non-nil: the UI relies on [] in the JSON, not null
	if got.History == nil {
		t.Error("History is nil, want an empty slice")
	}
	if len(got.History) != 0 {
		t.Errorf("History has %d buckets, want 0", len(got.History))
	}
}

// HistoryEndpoints looks back 5 days: older checks are left out.
func TestHistoryEndpointsDateFilter(t *testing.T) {
	database := newTestDB(t)

	id, err := InsertEndpoint(database, "https://filter.example")
	if err != nil {
		t.Fatalf("InsertEndpoint: %v", err)
	}

	now := time.Now().UTC()
	insertCheckAt(t, database, id, now.Add(-15*24*time.Hour), 200, 1)
	insertCheckAt(t, database, id, now.Add(-6*24*time.Hour), 200, 2)
	recent := now.Add(-4 * 24 * time.Hour)
	insertCheckAt(t, database, id, recent, 200, 3)

	got, err := HistoryEndpoints(false, database, id)
	if err != nil {
		t.Fatalf("HistoryEndpoints: %v", err)
	}
	want := []models.EndpointHistoryBucket{
		{Hour: recent.Format(hourLayout), Total: 1, Failures: 0, AvgDuration: 3},
	}
	if !reflect.DeepEqual(got.History, want) {
		t.Errorf("history = %+v, want %+v", got.History, want)
	}
}
