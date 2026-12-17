package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"github.com/HeadTDev/fitchallenge/internal/adapter/postgres"
	"github.com/HeadTDev/fitchallenge/internal/config"
	"github.com/jackc/pgx/v5"
)

const migrationsDir = "migrations"

func main() {
	direction := flag.String("dir", "up", "Migration direction: up or down")
	flag.Parse()

	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("❌ Invalid configuration: %v", err)
	}
	dsn := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
		cfg.DB.User, cfg.DB.Password, cfg.DB.Host, cfg.DB.Port, cfg.DB.Name)

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		log.Fatalf("❌ Unable to connect to database: %v", err)
	}
	defer conn.Close(ctx)

	if *direction == "up" {
		applied, err := postgres.MigrateUp(ctx, conn, migrationsDir)
		for _, file := range applied {
			fmt.Printf("🚀 Applied migration: %s\n", file)
		}
		if err != nil {
			log.Fatalf("❌ %v", err)
		}
		fmt.Println("✅ All migrations applied successfully.")
		return
	}

	rolledBack, err := postgres.MigrateDown(ctx, conn, migrationsDir)
	if err != nil {
		log.Fatalf("❌ %v", err)
	}
	if rolledBack != "" {
		fmt.Printf("⏪ Rolled back migration: %s\n", rolledBack)
	}
	fmt.Println("✅ Rollback complete.")
}
