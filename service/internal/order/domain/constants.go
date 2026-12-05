package domain

import "github.com/shopspring/decimal"

// Status is the order lifecycle. Transitions live on Order.
type Status string

const (
	StatusCreated   Status = "created"
	StatusCancelled Status = "cancelled"
)

// quoteScale is the number of decimal places stored for a quoted amount.
// Half away from zero matches shopspring's Round. Eight places cover FX and
// BTC-USD without using a float.
const quoteScale int32 = 8

var maxAmount = decimal.RequireFromString("1000000000000")
