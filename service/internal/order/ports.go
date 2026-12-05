package order

import (
	"context"
	"database/sql"

	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
	"github.com/thanh-tan-mit/hi-golang-template/kit/outbox"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/domain"
)

// RateSource is declared here and implemented by bootstrap from marketrate.
// The order package does not import that feature.
type RateSource interface {
	Quote(ctx context.Context, base, quote string) (RateQuote, error)
}

// OrderReader loads an order without locking it.
type OrderReader interface {
	FindOrder(ctx context.Context, id string) (domain.Order, error)
}

// OrderWriter persists changes on the caller's transaction, which is also the
// transaction of the idempotency row and the outbox row.
type OrderWriter interface {
	InsertOrder(ctx context.Context, tx *sql.Tx, order domain.Order) error
	FindOrderForUpdate(ctx context.Context, tx *sql.Tx, id string) (domain.Order, error)
	UpdateOrder(ctx context.Context, tx *sql.Tx, order domain.Order) error
}

// OutboxWriter appends an event on the same transaction as the order write.
type OutboxWriter interface {
	Insert(ctx context.Context, tx database.DBTX, event outbox.Event) error
}
