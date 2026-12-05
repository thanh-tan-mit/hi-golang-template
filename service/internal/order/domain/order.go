// Package domain is the order state machine. It does not know about HTTP or SQL.
package domain

import (
	"errors"
	"time"

	"github.com/shopspring/decimal"
)

var (
	ErrNotFound        = errors.New("order not found")
	ErrCannotCancel    = errors.New("order cannot be cancelled")
	ErrInvalidAmount   = errors.New("amount must be positive")
	ErrInvalidCurrency = errors.New("currency is not valid")
	ErrInvalidOrder    = errors.New("order is not valid")
	ErrInvalidRate     = errors.New("rate must be positive")
)

// Order is one quoted conversion owned by a single caller.
type Order struct {
	ID            string
	OwnerID       string
	BaseCurrency  string
	QuoteCurrency string
	AmountBase    decimal.Decimal
	Rate          decimal.Decimal
	AmountQuote   decimal.Decimal
	RateSource    string
	Status        Status
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// NewOrder checks the invariants and sets the initial state to created.
func NewOrder(id, owner, base, quote string, amount, rate decimal.Decimal, source string, now time.Time) (Order, error) {
	if id == "" || owner == "" || source == "" || now.IsZero() {
		return Order{}, ErrInvalidOrder
	}
	if err := ValidatePair(base, quote); err != nil {
		return Order{}, err
	}
	if !amount.IsPositive() || amount.GreaterThan(maxAmount) || amount.Exponent() < -quoteScale {
		return Order{}, ErrInvalidAmount
	}
	if !rate.IsPositive() || rate.GreaterThan(maxAmount) {
		return Order{}, ErrInvalidRate
	}
	return Order{
		ID:            id,
		OwnerID:       owner,
		BaseCurrency:  base,
		QuoteCurrency: quote,
		AmountBase:    amount,
		Rate:          rate,
		AmountQuote:   amount.Mul(rate).Round(quoteScale),
		RateSource:    source,
		Status:        StatusCreated,
		CreatedAt:     now.UTC(),
		UpdatedAt:     now.UTC(),
	}, nil
}

// Cancel moves a created order to cancelled. Any other state is refused.
func (o *Order) Cancel(now time.Time) error {
	if o.Status != StatusCreated {
		return ErrCannotCancel
	}
	if now.IsZero() {
		return ErrInvalidOrder
	}
	o.Status = StatusCancelled
	o.UpdatedAt = now.UTC()
	return nil
}

// ValidatePair checks the currency symbols. It does not ask a rate provider
// whether the pair is traded.
func ValidatePair(base, quote string) error {
	if err := validateCurrency(base); err != nil {
		return err
	}
	if err := validateCurrency(quote); err != nil {
		return err
	}
	if base == quote {
		return ErrInvalidCurrency
	}
	return nil
}

func validateCurrency(value string) error {
	if len(value) < 3 || len(value) > 8 {
		return ErrInvalidCurrency
	}
	for _, r := range value {
		if r < 'A' || r > 'Z' {
			return ErrInvalidCurrency
		}
	}
	return nil
}
