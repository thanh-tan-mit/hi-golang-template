package marketrate

import (
	"time"

	"github.com/shopspring/decimal"
)

// Pair is a base/quote market.
type Pair struct {
	Base  string
	Quote string
}

// Quote is one positive price from a named provider.
type Quote struct {
	Pair   Pair
	Price  decimal.Decimal
	Source string
}

// BoardResult is one pair from a fan-out. Err is set when every provider failed.
type BoardResult struct {
	Pair  Pair
	Quote Quote
	Err   error
}

// Config is how long a successful quote may be reused, and how the circuit
// breaker and fan-out behave. Provider order is the order of the providers
// passed to NewQuotes.
type Config struct {
	CacheTTL         time.Duration
	FetchTimeout     time.Duration
	FailureThreshold int
	OpenFor          time.Duration
	FanoutLimit      int
}
