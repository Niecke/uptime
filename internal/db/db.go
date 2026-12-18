package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"log/slog"
	"os"
	"time"

	_ "modernc.org/sqlite"

	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

// Layout every checked_at is written with and read back by. Values are stored
// as UTC text, so time.Parse yields UTC without an explicit location.
const checkedAtLayout = "2006-01-02 15:04:05"

func SetupDatabase() *sql.DB {
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "uptime.db"
	}
	return SetupDatabaseWithPath(dbPath)
}

func SetupDatabaseWithPath(path string) *sql.DB {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		panic(err)
	}

	// ensure SQLite does not produce any locking issues
	db.Exec("PRAGMA journal_mode=WAL")
	db.Exec("PRAGMA busy_timeout=5000") // wait rather than fail on lock contention
	db.SetMaxOpenConns(4)

	// must happen before the migrations so their tables are created in an
	// incremental database; an existing file is converted with one VACUUM
	start := time.Now()
	converted, err := ensureIncrementalAutoVacuum(db)
	if err != nil {
		panic(err)
	}
	if converted {
		slog.Info("Converted database to incremental auto_vacuum", "duration_ms", time.Since(start).Milliseconds())
	}

	goose.SetBaseFS(embedMigrations)

	if err := goose.SetDialect("sqlite3"); err != nil {
		panic(err)
	}

	if err := goose.Up(db, "migrations"); err != nil {
		panic(err)
	}

	return db
}

const autoVacuumIncremental = 2

// incrementalVacuumPages bounds how many free pages one retention run hands
// back to the filesystem (about 8 MB at 4 KiB pages). Whatever is left is
// picked up by the next run. It must stay > 0: incremental_vacuum(0) frees
// the whole freelist.
const incrementalVacuumPages = 2000

// ensureIncrementalAutoVacuum switches the database to auto_vacuum=INCREMENTAL.
// For a file that is not yet incremental this needs one full VACUUM. PRAGMA
// state is per connection and VACUUM cannot run inside a transaction, so all
// statements run on one pinned connection. It returns true if it converted.
func ensureIncrementalAutoVacuum(db *sql.DB) (converted bool, err error) {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return false, fmt.Errorf("get connection: %w", err)
	}
	defer conn.Close()

	var mode int
	if err := conn.QueryRowContext(ctx, "PRAGMA auto_vacuum").Scan(&mode); err != nil {
		return false, fmt.Errorf("read auto_vacuum: %w", err)
	}
	if mode == autoVacuumIncremental {
		return false, nil
	}

	if _, err := conn.ExecContext(ctx, "PRAGMA auto_vacuum = INCREMENTAL"); err != nil {
		return false, fmt.Errorf("set auto_vacuum: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "VACUUM"); err != nil {
		return false, fmt.Errorf("vacuum: %w", err)
	}
	if err := conn.QueryRowContext(ctx, "PRAGMA auto_vacuum").Scan(&mode); err != nil {
		return false, fmt.Errorf("read auto_vacuum: %w", err)
	}
	if mode != autoVacuumIncremental {
		return false, fmt.Errorf("auto_vacuum is %d after VACUUM, want %d", mode, autoVacuumIncremental)
	}
	return true, nil
}
