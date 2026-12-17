package postgres

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

const createMigrationsTable = `
	CREATE TABLE IF NOT EXISTS schema_migrations (
		version BIGINT PRIMARY KEY,
		applied_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
	)`

// MigrateUp applies every *.up.sql file in dir that is not yet recorded in schema_migrations,
// in filename order, each in its own transaction. It returns the applied file names.
func MigrateUp(ctx context.Context, conn *pgx.Conn, dir string) ([]string, error) {
	files, err := migrationFiles(ctx, conn, dir, ".up.sql")
	if err != nil {
		return nil, err
	}

	var applied []string
	for _, file := range files {
		version, err := migrationVersion(file)
		if err != nil {
			return applied, err
		}
		done, err := isApplied(ctx, conn, version)
		if err != nil {
			return applied, err
		}
		if done {
			continue
		}
		if err := runMigration(ctx, conn, file, "INSERT INTO schema_migrations (version) VALUES ($1)", version); err != nil {
			return applied, err
		}
		applied = append(applied, filepath.Base(file))
	}
	return applied, nil
}

// MigrateDown rolls back the most recently applied migration. It returns the rolled back
// file name, or "" when nothing was applied.
func MigrateDown(ctx context.Context, conn *pgx.Conn, dir string) (string, error) {
	files, err := migrationFiles(ctx, conn, dir, ".down.sql")
	if err != nil {
		return "", err
	}
	sort.Sort(sort.Reverse(sort.StringSlice(files)))

	for _, file := range files {
		version, err := migrationVersion(file)
		if err != nil {
			return "", err
		}
		done, err := isApplied(ctx, conn, version)
		if err != nil {
			return "", err
		}
		if !done {
			continue
		}
		if err := runMigration(ctx, conn, file, "DELETE FROM schema_migrations WHERE version = $1", version); err != nil {
			return "", err
		}
		return filepath.Base(file), nil
	}
	return "", nil
}

func migrationFiles(ctx context.Context, conn *pgx.Conn, dir, suffix string) ([]string, error) {
	if _, err := conn.Exec(ctx, createMigrationsTable); err != nil {
		return nil, fmt.Errorf("create schema_migrations table: %w", err)
	}

	files, err := filepath.Glob(filepath.Join(dir, "*"+suffix))
	if err != nil {
		return nil, fmt.Errorf("find migration files: %w", err)
	}
	sort.Strings(files)
	return files, nil
}

func isApplied(ctx context.Context, conn *pgx.Conn, version int64) (bool, error) {
	var exists bool
	err := conn.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)", version).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check migration %d status: %w", version, err)
	}
	return exists, nil
}

// runMigration executes the migration file and its bookkeeping statement atomically.
func runMigration(ctx context.Context, conn *pgx.Conn, file, recordSQL string, version int64) error {
	content, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("read migration %s: %w", file, err)
	}

	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction for %s: %w", file, err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after a successful commit

	if _, err := tx.Exec(ctx, string(content)); err != nil {
		return fmt.Errorf("migration %s failed: %w", filepath.Base(file), err)
	}
	if _, err := tx.Exec(ctx, recordSQL, version); err != nil {
		return fmt.Errorf("record migration %s: %w", filepath.Base(file), err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit migration %s: %w", filepath.Base(file), err)
	}
	return nil
}

func migrationVersion(file string) (int64, error) {
	prefix, _, _ := strings.Cut(filepath.Base(file), "_")
	version, err := strconv.ParseInt(prefix, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid migration file name %q: %w", filepath.Base(file), err)
	}
	return version, nil
}
