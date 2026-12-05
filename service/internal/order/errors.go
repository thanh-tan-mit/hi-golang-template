package order

import (
	"errors"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
	"github.com/thanh-tan-mit/hi-golang-template/kit/idempotency"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/constants"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/domain"
)

func mapError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrNotFound):
		return apperr.NewError(apperr.KindNotFound, constants.CodeOrderNotFound, "order not found")
	case errors.Is(err, domain.ErrCannotCancel):
		return apperr.NewError(apperr.KindPrecondition, constants.CodeOrderCannotCancel, "order cannot be cancelled")
	case errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, domain.ErrInvalidCurrency), errors.Is(err, domain.ErrInvalidOrder), errors.Is(err, domain.ErrInvalidRate):
		return apperr.NewError(apperr.KindInvalid, constants.CodeInvalidOrder, "order is not valid").WithCause(err)
	case errors.Is(err, idempotency.ErrConflict):
		return apperr.NewError(apperr.KindConflict, constants.CodeIdempotencyConflict, "idempotency key was used with a different request")
	default:
		var appErr *apperr.Error
		if errors.As(err, &appErr) {
			return err
		}
		return apperr.NewError(apperr.KindInternal, apperr.CodeInternal, "internal error").WithCause(err)
	}
}

func callerID(principal auth.Principal, ok bool) (string, error) {
	if !ok {
		return "", auth.ErrUnauthenticated
	}
	id, err := principal.CallerID()
	if err != nil {
		return "", auth.ErrUnauthenticated
	}
	return id, nil
}
