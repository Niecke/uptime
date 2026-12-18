package db

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"
)

type retentionStats struct {
	Deleted        int64
	FreelistBefore int64 // after the DELETE, before the incremental vacuum
	FreelistAfter  int64
	PagesFreed     int64
	SizeBytes      int64 // page_count * page_size after the vacuum
}

// runRetention deletes old check results and gives the freed pages back.
func runRetention(database *sql.DB, retentionDays int) (retentionStats, error) {
	var stats retentionStats
	retentionDaysString := fmt.Sprintf("-%d days", retentionDays)

	res, err := database.Exec(`
		DELETE FROM check_results
		WHERE checked_at < datetime('now', ?)
		`, retentionDaysString)
	if err != nil {
		return stats, fmt.Errorf("delete old records: %w", err)
	}
	if stats.Deleted, err = res.RowsAffected(); err != nil {
		return stats, fmt.Errorf("count deleted records: %w", err)
	}

	ctx := context.Background()
	conn, err := database.Conn(ctx)
	if err != nil {
		return stats, fmt.Errorf("get connection: %w", err)
	}
	defer conn.Close()

	if err := conn.QueryRowContext(ctx, "PRAGMA freelist_count").Scan(&stats.FreelistBefore); err != nil {
		return stats, fmt.Errorf("read freelist_count: %w", err)
	}

	// Query and drain instead of Exec: the pragma works one page per step and
	// the driver must be stepped until it is done.
	rows, err := conn.QueryContext(ctx, fmt.Sprintf("PRAGMA incremental_vacuum(%d)", incrementalVacuumPages))
	if err != nil {
		return stats, fmt.Errorf("incremental vacuum: %w", err)
	}
	for rows.Next() {
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return stats, fmt.Errorf("incremental vacuum: %w", err)
	}
	if err := rows.Close(); err != nil {
		return stats, fmt.Errorf("incremental vacuum: %w", err)
	}

	var pageCount, pageSize int64
	if err := conn.QueryRowContext(ctx, "PRAGMA freelist_count").Scan(&stats.FreelistAfter); err != nil {
		return stats, fmt.Errorf("read freelist_count: %w", err)
	}
	if err := conn.QueryRowContext(ctx, "PRAGMA page_count").Scan(&pageCount); err != nil {
		return stats, fmt.Errorf("read page_count: %w", err)
	}
	if err := conn.QueryRowContext(ctx, "PRAGMA page_size").Scan(&pageSize); err != nil {
		return stats, fmt.Errorf("read page_size: %w", err)
	}
	stats.PagesFreed = stats.FreelistBefore - stats.FreelistAfter
	stats.SizeBytes = pageCount * pageSize

	// last, so the truncation reaches the main file
	if _, err := conn.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		slog.Error("WAL checkpoint failed", "error", err)
	} else {
		slog.Error("WAL checkpoint completed")
	}

	return stats, nil
}

func CompactDatabase(database *sql.DB, retentionDays int) {
	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		stats, err := runRetention(database, retentionDays)
		if err != nil {
			slog.Error("Error during retention cleanup", "error", err)
			continue
		}
		slog.Info("Retention cleanup finished",
			"deleted", stats.Deleted,
			"pages_freed", stats.PagesFreed,
			"freelist_pages", stats.FreelistAfter,
			"db_size_bytes", stats.SizeBytes)
	}
}
