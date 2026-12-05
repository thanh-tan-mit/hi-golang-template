package marketrate

import (
	"context"
	"errors"
)

// ErrUnsupported means this source does not price the pair. The fallback
// chain tries the next source. It is not an upstream failure, so a circuit
// breaker does not count it.
var ErrUnsupported = errors.New("pair is not supported")

// Source is one way to price a pair. Decorators and the fallback chain
// implement it as well as the HTTP providers.
type Source interface {
	Quote(ctx context.Context, pair Pair) (Quote, error)
}

// Provider is one named source. NewQuotes wraps each one and tries them in
// slice order, which is the configured fallback order.
type Provider struct {
	Name   string
	Source Source
}
