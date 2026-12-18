package db

import (
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	models "niecke-it.de/uptime/internal/models"
)

func InsertEndpoint(db *sql.DB, url string) (int64, error) {
	if _, err := db.Exec("INSERT OR IGNORE INTO endpoints (url) VALUES (?)", url); err != nil {
		return 0, err
	}

	// Always read the id back rather than trusting LastInsertId: when OR IGNORE
	// skips the insert, LastInsertId still reports the connection's previous
	// insert rowid, which would silently map this url onto another endpoint.
	var endpointID int64
	if err := db.QueryRow("SELECT id FROM endpoints WHERE url = ?", url).Scan(&endpointID); err != nil {
		return 0, err
	}

	return endpointID, nil
}

// UpdateCertExpiry records when the certificate last seen on an endpoint
// expires. Only the latest value is kept.
func UpdateCertExpiry(db *sql.DB, endpointID int64, expiresAt time.Time) error {
	_, err := db.Exec("UPDATE endpoints SET cert_expires_at = ? WHERE id = ?",
		expiresAt.UTC().Format(checkedAtLayout), endpointID)
	return err
}

// setCertExpiries fills in CertExpiresAt for every entry with a recorded
// certificate. It is a query of its own to leave listEndpointsQuery untouched.
func setCertExpiries(db *sql.DB, endpoints []models.EndpointStatus) error {
	index := make(map[int64]int, len(endpoints))
	for i, e := range endpoints {
		index[e.ID] = i
	}

	// CAST for the same reason as checked_at in ListEndpoints
	rows, err := db.Query("SELECT id, CAST(cert_expires_at AS TEXT) FROM endpoints WHERE cert_expires_at IS NOT NULL")
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		var value string
		if err := rows.Scan(&id, &value); err != nil {
			return err
		}
		i, ok := index[id]
		if !ok {
			continue
		}
		parsed, err := time.Parse(checkedAtLayout, value)
		if err != nil {
			slog.Error("Unparsable cert_expires_at", "endpoint_id", id, "value", value, "error", err)
			continue
		}
		endpoints[i].CertExpiresAt = &parsed
	}
	return rows.Err()
}

// listEndpointsQuery is the query behind ListEndpoints. It is a constant so the
// plan test and the benchmark run exactly what the function runs.
const listEndpointsQuery = `
	WITH latest AS (
		-- one index seek per endpoint instead of scanning the whole index:
		-- the subquery walks idx_check_results_history backwards and stops at
		-- the first row; id DESC breaks ties so each endpoint yields one row
		SELECT cr.endpoint_id, cr.checked_at, cr.status_code, cr.duration_ms
		FROM endpoints le
		JOIN check_results cr ON cr.id = (
			SELECT c2.id FROM check_results c2
			WHERE c2.endpoint_id = le.id
			ORDER BY c2.checked_at DESC, c2.id DESC
			LIMIT 1)
	),
	stats AS (
		SELECT endpoint_id,
		       COUNT(*) AS total,
		       SUM(CASE WHEN status_code >= 200 AND status_code < 400 THEN 1 ELSE 0 END) AS success
		FROM check_results
		WHERE checked_at > datetime('now', ?)
		GROUP BY endpoint_id
	)
	SELECT e.id, e.url,
	       COALESCE(l.status_code, 0),
	       CAST(l.checked_at AS TEXT),
	       COALESCE(l.duration_ms, 0),
	       COALESCE(s.success, 0),
	       COALESCE(s.total, 0)
	FROM endpoints e
	-- LEFT so a configured endpoint that has not been checked yet still shows up
	LEFT JOIN latest l ON l.endpoint_id = e.id
	LEFT JOIN stats  s ON s.endpoint_id = e.id
	ORDER BY e.id
`

func ListEndpoints(tracingLog bool, db *sql.DB, retentionDays int) ([]models.EndpointStatus, error) {
	retentionDaysString := fmt.Sprintf("-%d days", retentionDays)
	slog.Debug("ListEndpoints called", "retentionDays", retentionDays, "retentionDaysString", retentionDaysString)
	tracing_start := time.Now()
	result, err := db.Query(listEndpointsQuery, retentionDaysString)

	tracing_end := time.Now()
	tracing_duration := tracing_end.Sub(tracing_start)
	if tracingLog {
		slog.Info("Tracing duration of the SQL.", "duration_ms", tracing_duration.Milliseconds(), "tracing_type", "sql", "command", "ListEndpoints")
	}
	if err != nil {
		slog.Error("Error while fetching endpoint list", "error", err.Error())
		return nil, err
	}

	defer result.Close()

	var s []models.EndpointStatus
	for result.Next() {
		var success int64
		var total int64
		// checked_at is selected with CAST(... AS TEXT): read straight from the
		// DATETIME column the driver would return a time.Time, which database/sql
		// would format as RFC 3339 and checkedAtLayout could not parse. The CAST
		// keeps the stored text. NULL means the endpoint has never been checked.
		var checkedAt sql.NullString
		var t models.EndpointStatus
		if err := result.Scan(&t.ID, &t.URL, &t.StatusCode, &checkedAt, &t.Duration, &success, &total); err != nil {
			slog.Error("Error while processing endpoint list", "error", err.Error())
			return nil, err
		}
		if checkedAt.Valid {
			parsed, err := time.Parse(checkedAtLayout, checkedAt.String)
			if err != nil {
				slog.Error("Unparsable checked_at", "endpoint_id", t.ID, "value", checkedAt.String, "error", err)
			} else {
				t.CheckedAt = parsed
			}
		}
		// guard the division: an endpoint with no results in the retention window
		// would otherwise yield NaN, which encoding/json refuses to marshal
		if total > 0 {
			t.UptimePercentage = float32(success) / float32(total)
		}
		t.UptimeDays = retentionDays
		s = append(s, t)
	}
	if err := setCertExpiries(db, s); err != nil {
		slog.Error("Error while fetching certificate expiries", "error", err.Error())
		return nil, err
	}
	return s, nil
}

// HistoryLookbackDays is the length of the hourly history window.
const HistoryLookbackDays = 5

func HistoryEndpoints(tracingLog bool, db *sql.DB, endpointID int64) (models.EndpointHistory, error) {
	var endpointHistory models.EndpointHistory
	tracing_start := time.Now()
	result := db.QueryRow(`
		SELECT e.id, e.url
		FROM endpoints e
		WHERE e.id = ?
	`, endpointID)
	tracing_end := time.Now()
	tracing_duration := tracing_end.Sub(tracing_start)
	if tracingLog {
		slog.Info("Tracing duration of the SQL.", "duration_ms", tracing_duration.Milliseconds(), "tracing_type", "sql", "command", "HistoryEndpoints_1")
	}

	if err := result.Scan(&endpointHistory.ID, &endpointHistory.URL); err != nil {
		if err == sql.ErrNoRows {
			slog.Error("Unkown endpoint id", "endpoint_id", endpointID)
			return endpointHistory, models.ErrNotFound
		}
		slog.Error("Error while processing endpoint data", "error", err)
		return endpointHistory, err
	}

	// TODO: add history lenght as api param
	lookbackDays := fmt.Sprintf("-%d days", HistoryLookbackDays)
	endpointHistory.LookbackDays = HistoryLookbackDays
	tracing_start = time.Now()
	resultHistory, err := db.Query(`
		SELECT strftime('%Y-%m-%dT%H', cr.checked_at) AS hour,
       		COUNT(*) AS total,
       		SUM(CASE WHEN cr.status_code = 0 OR cr.status_code >= 400 THEN 1 ELSE 0 END) AS failures,
       		CAST(AVG(cr.duration_ms) AS INTEGER) AS avg_duration_ms
		FROM check_results cr
		WHERE cr.endpoint_id = ?
			AND cr.checked_at > datetime('now', ?)
		GROUP BY hour
		ORDER BY hour
	`, endpointID, lookbackDays)
	tracing_end = time.Now()
	tracing_duration = tracing_end.Sub(tracing_start)
	if tracingLog {
		slog.Info("Tracing duration of the SQL.", "duration_ms", tracing_duration.Milliseconds(), "tracing_type", "sql", "command", "HistoryEndpoints_2")
	}

	if err != nil {
		slog.Error("Error while fetching endpoint data", "error", err.Error())
		return endpointHistory, err
	}
	defer resultHistory.Close()

	endpointHistory.History = []models.EndpointHistoryBucket{}
	for resultHistory.Next() {
		var b models.EndpointHistoryBucket
		if err := resultHistory.Scan(&b.Hour, &b.Total, &b.Failures, &b.AvgDuration); err != nil {
			slog.Error("Error while processing endpoint history", "error", err.Error())
			return endpointHistory, err
		}
		endpointHistory.History = append(endpointHistory.History, b)
	}

	return endpointHistory, nil
}
