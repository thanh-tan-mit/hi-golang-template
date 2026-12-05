package order

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
	"github.com/thanh-tan-mit/hi-golang-template/kit/outbox"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/constants"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/domain"
)

// CancelOrder moves an owned order to cancelled and appends an outbox event
// in the same transaction.
type CancelOrder struct {
	DB     *sql.DB
	Orders OrderWriter
	Outbox OutboxWriter
	Now    func() time.Time
	NewID  func() string
}

// Execute cancels orderID for the caller on ctx.
func (c CancelOrder) Execute(ctx context.Context, orderID string) (OrderView, error) {
	caller, err := callerID(auth.PrincipalFrom(ctx))
	if err != nil {
		return OrderView{}, err
	}
	var response OrderView
	err = database.WithinTransactionRetry(ctx, c.DB, database.DefaultTxAttempts, func(ctx context.Context, tx *sql.Tx) error {
		response = OrderView{}
		order, err := c.Orders.FindOrderForUpdate(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if order.OwnerID != caller {
			return domain.ErrNotFound
		}
		now := c.now()
		if err := order.Cancel(now); err != nil {
			return err
		}
		if err := c.Orders.UpdateOrder(ctx, tx, order); err != nil {
			return err
		}
		payload, err := encodeOrder(order)
		if err != nil {
			return err
		}
		if err := c.Outbox.Insert(ctx, tx, outbox.Event{
			ID:            c.id(),
			AggregateType: constants.AggregateOrder,
			AggregateID:   order.ID,
			Type:          constants.EventOrderCancelled,
			Payload:       payload,
			CreatedAt:     now,
		}); err != nil {
			return err
		}
		response = viewFrom(order)
		return nil
	})
	if err != nil {
		return OrderView{}, mapError(err)
	}
	return response, nil
}

func (c CancelOrder) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c CancelOrder) id() string {
	if c.NewID != nil {
		return c.NewID()
	}
	return uuid.NewString()
}
