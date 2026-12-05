package bootstrap

import (
	"context"
	"log/slog"

	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
	"github.com/thanh-tan-mit/hi-golang-template/kit/httpserver"
	"github.com/thanh-tan-mit/hi-golang-template/kit/lifecycle"
	"github.com/thanh-tan-mit/hi-golang-template/kit/telemetry"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/config"
)

// RunAPI wires the HTTP process and blocks until shutdown.
func RunAPI(ctx context.Context, log *slog.Logger, settings config.Settings) error {
	db, err := database.Open(ctx, database.Config{DSN: settings.MySQLDSN})
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	shutdown, err := telemetry.Setup(ctx, telemetry.Config{
		Service:     settings.ServiceName,
		Endpoint:    settings.OTLPEndpoint,
		SampleRatio: settings.SampleRatio,
	})
	if err != nil {
		return err
	}
	defer func() { _ = shutdown(context.Background()) }()

	_, authn, create, get, cancel, quotes, err := wireOrders(ctx, log, db, settings)
	if err != nil {
		return err
	}
	handler, err := newHandler(log, db, settings, authn, create, get, cancel, quotes)
	if err != nil {
		return err
	}
	return lifecycle.Run(ctx, log, settings.ShutdownTimeout, httpserver.New(settings.HTTPAddress, handler, nil))
}
