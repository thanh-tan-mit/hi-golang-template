// Package constants holds order values that are not part of the state machine.
package constants

import "time"

const (
	OperationCreate = "order.create"
	AggregateOrder  = "order"

	EventOrderCreated   = "order.created"
	EventOrderCancelled = "order.cancelled"

	ScopeOrdersRead  = "orders:read"
	ScopeOrdersWrite = "orders:write"
	RoleCustomer     = "customer"

	ConsumerName = "order-worker"

	// ReplayStatus is the status stored with a successful create so a replay
	// returns the same code the HTTP adapter writes.
	ReplayStatus          = 201
	MaxRequestBytes       = 1 << 16
	IdempotencyMin        = 8
	IdempotencyMax        = 128
	DefaultIdempotencyTTL = 24 * time.Hour

	CodeInvalidOrder          = "invalid_order"
	CodeRateUnavailable       = "rate_unavailable"
	CodeInvalidIdempotencyKey = "invalid_idempotency_key"
	CodeInvalidBody           = "invalid_body"
	CodeBodyTooLarge          = "body_too_large"
	CodeOrderNotFound         = "order_not_found"
	CodeOrderCannotCancel     = "order_cannot_cancel"
	CodeIdempotencyConflict   = "idempotency_conflict"
)
