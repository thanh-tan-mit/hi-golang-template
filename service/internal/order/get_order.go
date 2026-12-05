package order

import (
	"context"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/domain"
)

// GetOrder returns an order only to its owner. Another caller's id looks like
// a missing order so existence does not leak.
type GetOrder struct {
	Orders OrderReader
}

// Execute loads the order for the caller on ctx.
func (g GetOrder) Execute(ctx context.Context, orderID string) (OrderView, error) {
	caller, err := callerID(auth.PrincipalFrom(ctx))
	if err != nil {
		return OrderView{}, err
	}
	order, err := g.Orders.FindOrder(ctx, orderID)
	if err != nil {
		return OrderView{}, mapError(err)
	}
	if order.OwnerID != caller {
		return OrderView{}, mapError(domain.ErrNotFound)
	}
	return viewFrom(order), nil
}
