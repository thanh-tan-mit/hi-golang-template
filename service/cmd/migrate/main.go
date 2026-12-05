package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/config"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/migrate"
)

func main() {
	settings, err := config.Load()
	if err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}
	db, err := database.Open(context.Background(), database.Config{DSN: settings.MySQLDSN})
	if err != nil {
		slog.Error("open database", "error", err)
		os.Exit(1)
	}
	defer func() { _ = db.Close() }()
	if err := migrate.Apply(context.Background(), db); err != nil {
		slog.Error("migrate", "error", err)
		os.Exit(1)
	}
	slog.Info("migrations applied")
}
