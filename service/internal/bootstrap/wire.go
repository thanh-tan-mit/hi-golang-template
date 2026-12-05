package bootstrap

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/thanh-tan-mit/hi-golang-template/kit/outbox"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/config"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/mysqlstore"
)

func wireOrders(_ context.Context, log *slog.Logger, db *sql.DB, settings config.Settings) (*mysqlstore.Repository, authenticators, order.CreateOrder, order.GetOrder, order.CancelOrder, marketrate.Quotes, error) {
	repo, err := mysqlstore.Open(db)
	if err != nil {
		return nil, authenticators{}, order.CreateOrder{}, order.GetOrder{}, order.CancelOrder{}, marketrate.Quotes{}, err
	}
	authn, err := buildAuth(settings)
	if err != nil {
		return nil, authenticators{}, order.CreateOrder{}, order.GetOrder{}, order.CancelOrder{}, marketrate.Quotes{}, err
	}
	rates, quotes, err := newRates(settings, log)
	if err != nil {
		return nil, authenticators{}, order.CreateOrder{}, order.GetOrder{}, order.CancelOrder{}, marketrate.Quotes{}, err
	}
	store := outbox.Store{}
	create := order.CreateOrder{
		DB: db, Orders: repo, Outbox: store, Rates: rates, TTL: settings.IdempotencyTTL,
	}
	get := order.GetOrder{Orders: repo}
	cancel := order.CancelOrder{DB: db, Orders: repo, Outbox: store}
	return repo, authn, create, get, cancel, *quotes, nil
}
