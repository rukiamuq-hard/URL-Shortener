//go:build integration

// Start:
//
//	go test -tags=integration ./test/integration/...
//
// In default postgres start in container, need to start Docker before testing.
//
//	TEST_DATABASE_URL=postgres://user:pass@127.0.0.1:5432/urlshortener_test?sslmode=disable
package integration

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Path is relative to the test directory (test/integration).
const migrationsDir = "../../internal/platform/postgres/migration"

var testDB *sql.DB

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		var stop func()
		var err error
		dsn, stop, err = startPostgresContainer(ctx)
		if err != nil {
			log.Printf("failed to start Postgres container (is Docker running?): %v", err)
			log.Printf("or set TEST_DATABASE_URL for an existing test database")
			return 1
		}
		defer stop()
	} else if !strings.Contains(strings.ToLower(dsn), "test") {
		log.Printf("refused: database name in TEST_DATABASE_URL must contain \"test\", tests recreate tables")
		return 1
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Printf("sql.Open: %v", err)
		return 1
	}
	defer db.Close()

	pingCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		log.Printf("database is unreachable: %v", err)
		return 1
	}

	if err := applyMigrations(ctx, db); err != nil {
		log.Printf("failed to apply migrations: %v", err)
		return 1
	}

	testDB = db
	return m.Run()
}

// applyMigrations executes the "-- +goose Up" sections of all migration files in name order.
// The goose library is not required: migrations are plain SQL with marker comments.
func applyMigrations(ctx context.Context, db *sql.DB) error {
	files, err := filepath.Glob(filepath.Join(migrationsDir, "*.sql"))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no migration files in %s", migrationsDir)
	}
	sort.Strings(files)

	// clean start: tests must not depend on leftover state from a previous run
	if _, err := db.ExecContext(ctx, `DROP TABLE IF EXISTS links, users CASCADE`); err != nil {
		return err
	}

	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		up, err := gooseUp(string(raw))
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(f), err)
		}
		// pgx sends queries without arguments using the simple protocol, so
		// multiple SQL statements are allowed in a single migration.
		if _, err := db.ExecContext(ctx, up); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(f), err)
		}
	}
	return nil
}

func gooseUp(src string) (string, error) {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	_, afterUp, ok := strings.Cut(src, "-- +goose Up")
	if !ok {
		return "", fmt.Errorf("missing \"-- +goose Up\" section")
	}
	up, _, _ := strings.Cut(afterUp, "-- +goose Down")
	return up, nil
}

// resetDB clears data between tests. The schema remains.
func resetDB(t *testing.T) {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(), `TRUNCATE links, users`); err != nil {
		t.Fatalf("truncating tables: %v", err)
	}
}