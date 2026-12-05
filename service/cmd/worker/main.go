package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/thanh-tan-mit/hi-golang-template/kit/logging"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/bootstrap"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/config"
)

func main() {
	settings, err := config.Load()
	if err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}
	log := logging.New(os.Stdout, logging.Config{Service: settings.ServiceName + "-worker", Level: settings.LogLevel})
	if err := bootstrap.RunWorker(context.Background(), log, settings); err != nil {
		log.Error("process stopped", "error", err)
		os.Exit(1)
	}
}
