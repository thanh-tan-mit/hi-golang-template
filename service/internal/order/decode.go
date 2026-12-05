package order

import (
	"regexp"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/constants"
)

var idempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{7,127}$`)

func validateIdempotencyKey(key string) error {
	if len(key) < constants.IdempotencyMin || len(key) > constants.IdempotencyMax || !idempotencyKeyPattern.MatchString(key) {
		return apperr.NewError(apperr.KindInvalid, constants.CodeInvalidIdempotencyKey, "idempotency key is invalid")
	}
	return nil
}
