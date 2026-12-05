package order

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
	"github.com/thanh-tan-mit/hi-golang-template/kit/idempotency"
	"github.com/thanh-tan-mit/hi-golang-template/kit/outbox"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/constants"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/domain"
)

// CreateOrder quotes a rate and stores the order, the idempotency record and
// the outbox event in one transaction.
type CreateOrder struct {
	DB     *sql.DB
	Orders OrderWriter
	Outbox OutboxWriter
	Rates  RateSource
	TTL    time.Duration
	Now    func() time.Time
	NewID  func() string
}

// Execute requires Idempotency-Key. A completed record is returned before the
// rate provider is called. The transaction in Execute remains the authority
// when the record is missing or still in progress.
func (c CreateOrder) Execute(ctx context.Context, cmd CreateCommand) (CreateResult, error) {
	caller, err := callerID(auth.PrincipalFrom(ctx))
	if err != nil {
		return CreateResult{}, err
	}
	if err := validateIdempotencyKey(cmd.IdempotencyKey); err != nil {
		return CreateResult{}, err
	}
	hash, err := hashCommand(cmd)
	if err != nil {
		return CreateResult{}, mapError(err)
	}
	scope, err := idempotency.NewScope(caller, constants.OperationCreate)
	if err != nil {
		return CreateResult{}, mapError(err)
	}
	req := idempotency.Request{Scope: scope, Key: cmd.IdempotencyKey, Hash: hash, TTL: c.ttl()}
	if replay, ok, err := (idempotency.Store{}).Lookup(ctx, c.DB, req); err != nil {
		return CreateResult{}, mapError(err)
	} else if ok {
		return resultFrom(replay.Body, true)
	}
	amount, err := decimal.NewFromString(cmd.Amount)
	if err != nil {
		return CreateResult{}, apperr.NewError(apperr.KindInvalid, constants.CodeInvalidOrder, "amount is not a decimal")
	}
	if err := domain.ValidatePair(cmd.BaseCurrency, cmd.QuoteCurrency); err != nil {
		return CreateResult{}, mapError(err)
	}
	quote, err := c.Rates.Quote(ctx, cmd.BaseCurrency, cmd.QuoteCurrency)
	if err != nil {
		return CreateResult{}, apperr.NewError(apperr.KindUnavailable, constants.CodeRateUnavailable, "rate is unavailable").WithCause(err)
	}
	response, err := (idempotency.Store{}).Execute(ctx, c.DB, req, func(ctx context.Context, tx *sql.Tx) (idempotency.Response, error) {
		return c.write(ctx, tx, caller, cmd, amount, quote)
	})
	if err != nil {
		return CreateResult{}, mapError(err)
	}
	return resultFrom(response.Body, response.IsReplay)
}

func (c CreateOrder) write(ctx context.Context, tx *sql.Tx, caller string, cmd CreateCommand, amount decimal.Decimal, quote RateQuote) (idempotency.Response, error) {
	now := c.now()
	order, err := domain.NewOrder(c.id(), caller, cmd.BaseCurrency, cmd.QuoteCurrency, amount, quote.Price, quote.Source, now)
	if err != nil {
		return idempotency.Response{}, err
	}
	if err := c.Orders.InsertOrder(ctx, tx, order); err != nil {
		return idempotency.Response{}, err
	}
	payload, err := encodeOrder(order)
	if err != nil {
		return idempotency.Response{}, err
	}
	if err := c.Outbox.Insert(ctx, tx, outbox.Event{
		ID:            c.id(),
		AggregateType: constants.AggregateOrder,
		AggregateID:   order.ID,
		Type:          constants.EventOrderCreated,
		Payload:       payload,
		CreatedAt:     now,
	}); err != nil {
		return idempotency.Response{}, err
	}
	return idempotency.Response{Status: constants.ReplayStatus, Body: payload}, nil
}

func resultFrom(body []byte, replay bool) (CreateResult, error) {
	view, err := decodeView(body)
	if err != nil {
		return CreateResult{}, err
	}
	return CreateResult{Order: view, Body: append([]byte(nil), body...), IsReplay: replay}, nil
}

func (c CreateOrder) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c CreateOrder) id() string {
	if c.NewID != nil {
		return c.NewID()
	}
	return uuid.NewString()
}

func (c CreateOrder) ttl() time.Duration {
	if c.TTL > 0 {
		return c.TTL
	}
	return constants.DefaultIdempotencyTTL
}
