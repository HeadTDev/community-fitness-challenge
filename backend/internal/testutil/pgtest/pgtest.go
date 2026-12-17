// Package pgtest provides a migrated PostgreSQL database for repository tests.
package pgtest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/HeadTDev/fitchallenge/internal/adapter/postgres"
	"github.com/HeadTDev/fitchallenge/internal/config"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

// Image matches the postgres service in docker-compose.yml.
const image = "postgres:18.7-alpine"

var (
	containerOnce sync.Once
	containerDSN  string
	containerErr  error
)

// NewPool returns a connection pool on a fully migrated database.
//
// With DB_HOST set (`make test` inside the compose stack) it uses that database.
// Otherwise it starts one throwaway Postgres container per test binary; Ryuk removes it
// when the binary exits. Without Docker the test is skipped locally but fails in CI.
func NewPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()

	if os.Getenv("DB_HOST") != "" {
		cfg, err := config.LoadConfig()
		if err != nil {
			t.Fatalf("load config: %v", err)
		}
		pool, err := postgres.NewConnection(ctx, cfg)
		if err != nil {
			t.Fatalf("connect to DB_HOST database: %v", err)
		}
		t.Cleanup(pool.Close)
		return pool
	}

	containerOnce.Do(func() { containerDSN, containerErr = startContainer(ctx) })
	if containerErr != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("postgres test container: %v", containerErr)
		}
		t.Skipf("postgres test container unavailable (is Docker running?): %v", containerErr)
	}

	pool, err := pgxpool.New(ctx, containerDSN)
	if err != nil {
		t.Fatalf("connect to postgres test container: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func startContainer(ctx context.Context) (string, error) {
	ctr, err := tcpostgres.Run(ctx, image,
		tcpostgres.WithDatabase("fitchallenge_test"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		return "", fmt.Errorf("start container: %w", err)
	}

	dsn, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return "", fmt.Errorf("connection string: %w", err)
	}

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return "", fmt.Errorf("connect: %w", err)
	}
	defer conn.Close(ctx)

	if _, err := postgres.MigrateUp(ctx, conn, migrationsDir()); err != nil {
		return "", fmt.Errorf("migrate: %w", err)
	}
	return dsn, nil
}

func migrationsDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "migrations")
}
