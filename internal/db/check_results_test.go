package db

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"niecke-it.de/uptime/internal/models"
)

func TestInsertCheckResult(t *testing.T) {
	database := newTestDB(t)

	id, err := InsertEndpoint(database, "https://insert.example")
	if err != nil {
		t.Fatalf("InsertEndpoint: %v", err)
	}

	full := models.HealthResult{
		URL:        "https://insert.example",
		StatusCode: 503,
		Duration:   120 * time.Millisecond,
		Headers:    map[string]string{"server": "test"},
		Err:        errors.New("service unavailable"),
	}
	if err := InsertCheckResult(database, id, full); err != nil {
		t.Fatalf("InsertCheckResult: %v", err)
	}

	var (
		endpointID int64
		status     int
		duration   int64
		headers    sql.NullString
		errText    sql.NullString
	)
	err = database.QueryRow(`SELECT endpoint_id, status_code, duration_ms, headers, err
		FROM check_results ORDER BY id LIMIT 1`).Scan(&endpointID, &status, &duration, &headers, &errText)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if endpointID != id {
		t.Errorf("endpoint_id = %d, want %d", endpointID, id)
	}
	if status != 503 {
		t.Errorf("status_code = %d, want 503", status)
	}
	if duration != 120 {
		t.Errorf("duration_ms = %d, want 120", duration)
	}
	if !headers.Valid || headers.String != `{"server":"test"}` {
		t.Errorf("headers = %+v, want {\"server\":\"test\"}", headers)
	}
	if !errText.Valid || errText.String != "service unavailable" {
		t.Errorf("err = %+v, want \"service unavailable\"", errText)
	}

	// a result without headers stores SQL NULL
	plain := models.HealthResult{URL: "https://insert.example", StatusCode: 200, Duration: 5 * time.Millisecond}
	if err := InsertCheckResult(database, id, plain); err != nil {
		t.Fatalf("InsertCheckResult without headers: %v", err)
	}
	var noHeaders sql.NullString
	if err := database.QueryRow(`SELECT headers FROM check_results ORDER BY id DESC LIMIT 1`).Scan(&noHeaders); err != nil {
		t.Fatalf("read back second row: %v", err)
	}
	if noHeaders.Valid {
		t.Errorf("headers = %q, want NULL", noHeaders.String)
	}
}

func TestInsertCheckResultUnknownEndpoint(t *testing.T) {
	// SQLite only enforces foreign keys when the pragma is on for the
	// connection. Production does not enable it (SetupDatabaseWithPath), so
	// there such an insert succeeds. This test turns it on through the DSN to
	// verify the constraint declared in the schema and the error return.
	database := SetupDatabaseWithPath(filepath.Join(t.TempDir(), "t.db") + "?_pragma=foreign_keys(1)")
	t.Cleanup(func() { database.Close() })

	hr := models.HealthResult{URL: "https://x.example", StatusCode: 200, Duration: time.Millisecond}

	err := InsertCheckResult(database, 999, hr)
	if err == nil {
		t.Fatal("InsertCheckResult for unknown endpoint: want error, got nil")
	}
	if !strings.Contains(err.Error(), "FOREIGN KEY constraint failed") {
		t.Errorf("error = %v, want it to contain \"FOREIGN KEY constraint failed\"", err)
	}

	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM check_results`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Errorf("check_results has %d rows, want 0", n)
	}

	// control: an existing endpoint works on the same database
	id, err := InsertEndpoint(database, "https://known.example")
	if err != nil {
		t.Fatalf("InsertEndpoint: %v", err)
	}
	if err := InsertCheckResult(database, id, hr); err != nil {
		t.Errorf("InsertCheckResult for existing endpoint: %v", err)
	}
}
