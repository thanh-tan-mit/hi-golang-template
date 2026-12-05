package bootstrap

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/service/internal/config"
)

func TestRunWorkerRejectsShortShutdown(t *testing.T) {
	err := RunWorker(context.Background(), slog.New(slog.DiscardHandler), config.Settings{
		ShutdownTimeout: time.Second,
		MySQLDSN:        "unused",
	})
	if err == nil || !strings.Contains(err.Error(), "SHUTDOWN_TIMEOUT") {
		t.Fatalf("err = %v", err)
	}
}
