package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	models "niecke-it.de/uptime/internal/models"
)

func InsertCheckResult(db *sql.DB, endpointID int64, result models.HealthResult) error {
	errorString := ""
	if result.Err != nil {
		errorString = result.Err.Error()
	}

	// TODO: refactor?
	var headersValue any
	if len(result.Headers) > 0 {
		b, err := json.Marshal(result.Headers)
		if err != nil {
			return fmt.Errorf("marshal headers: %w", err)
		}
		headersValue = string(b)
	} else {
		headersValue = nil // store SQL NULL, not "{}" or ""
	}

	_, err := db.Exec(`INSERT INTO check_results (endpoint_id, checked_at, status_code, duration_ms, headers, err) 
		VALUES (?, ?, ?, ?, ?, ?)`,
		endpointID,
		time.Now().UTC().Format(checkedAtLayout),
		result.StatusCode,
		result.Duration.Milliseconds(),
		headersValue,
		errorString,
	)

	if err != nil {
		return err
	}

	return nil
}
