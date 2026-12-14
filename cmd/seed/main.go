package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"loop.com/server/internal/config"
	"loop.com/server/internal/platform/database"
	"loop.com/server/internal/task"
)

func main() {
	if err := run(); err != nil {
		slog.Error("Task seeding failed", "error", err)
		os.Exit(1)
	}

	slog.Info("Task catalogue seeded successfully")
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	db, err := database.Open(cfg.Database)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer database.Close(db)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := db.WithContext(ctx).AutoMigrate(&task.Task{}); err != nil {
		return fmt.Errorf("migrate task catalogue: %w", err)
	}

	if err := task.Seed(ctx, db); err != nil {
		return fmt.Errorf("seed task catalogue: %w", err)
	}

	return nil
}
