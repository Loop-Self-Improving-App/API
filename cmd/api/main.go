package main

import (
	"log/slog"
	"os"

	"loop.com/server/internal/alarm"
	"loop.com/server/internal/app"
	"loop.com/server/internal/config"
	"loop.com/server/internal/onboarding"
	"loop.com/server/internal/platform/auth"
	"loop.com/server/internal/platform/database"
	"loop.com/server/internal/task"
	"loop.com/server/internal/user"
)

func main() {
	cfg, err := config.Load()

	if err != nil {
		slog.Error("Configuration failed", "error", err)
		os.Exit(1)
	}

	logger := slog.New(
		slog.NewTextHandler(os.Stdout, nil),
	)
	slog.SetDefault(logger)

	db, err := database.Open(cfg.Database)

	if err != nil {
		logger.Error("Database connection failed", "error", err)
		os.Exit(1)
	}

	defer database.Close(db)

	if err := db.AutoMigrate(&user.User{}, &user.AuthIdentity{}, &onboarding.Onboarding{}, &alarm.Alarm{}, &task.Task{}, &task.UserTaskSelection{}); err != nil {
		logger.Error("Database migration failed", "error", err)
		os.Exit(1)
	}

	application := app.New(
		cfg,
		logger,
		db,
	)

	auth.NewAuth(cfg)

	if err := application.Run(); err != nil {
		logger.Error("Application failed", "error", err)
		os.Exit(1)
	}
}
