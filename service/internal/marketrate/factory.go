package marketrate

import (
	"errors"
	"log/slog"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/resilience"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/constants"
)

// Quotes is the fallback chain the rest of the service calls.
type Quotes struct {
	chain Chain
	limit int
}

// NewQuotes wraps each provider with a circuit breaker, a cache and a log
// line, then tries them in slice order. Bootstrap chooses the providers.
func NewQuotes(cfg Config, log *slog.Logger, providers []Provider) (Quotes, error) {
	if log == nil || len(providers) == 0 {
		return Quotes{}, errors.New("marketrate: logger and providers are required")
	}
	threshold := cfg.FailureThreshold
	if threshold <= 0 {
		threshold = 3
	}
	openFor := cfg.OpenFor
	if openFor <= 0 {
		openFor = 30 * time.Second
	}
	sources := make([]namedSource, 0, len(providers))
	for _, provider := range providers {
		if provider.Name == "" || provider.Source == nil {
			return Quotes{}, errors.New("marketrate: provider name and source are required")
		}
		breaker, err := resilience.New(resilience.Config{FailureThreshold: threshold, OpenFor: openFor})
		if err != nil {
			return Quotes{}, err
		}
		fetchTimeout := cfg.FetchTimeout
		if fetchTimeout <= 0 {
			fetchTimeout = constants.DefaultFetchTimeout
		}
		wrapped := newCache(breakerSource{next: provider.Source, breaker: breaker}, cfg.CacheTTL, fetchTimeout)
		sources = append(sources, namedSource{
			name:   provider.Name,
			source: loggingSource{name: provider.Name, next: wrapped, logger: log},
		})
	}
	limit := cfg.FanoutLimit
	if limit <= 0 {
		limit = constants.DefaultFanoutLimit
	}
	return Quotes{chain: Chain{sources: sources}, limit: limit}, nil
}
