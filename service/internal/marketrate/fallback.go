package marketrate

import (
	"context"
	"errors"
	"fmt"
)

type namedSource struct {
	name   string
	source Source
}

// Chain tries sources in order. An unsupported pair is skipped. Any other
// error is remembered and the next source is tried.
type Chain struct {
	sources []namedSource
}

// Quote returns the first successful quote.
func (c Chain) Quote(ctx context.Context, pair Pair) (Quote, error) {
	var failures []error
	for _, source := range c.sources {
		quote, err := source.source.Quote(ctx, pair)
		if err == nil {
			return quote, nil
		}
		if errors.Is(err, ErrUnsupported) {
			continue
		}
		failures = append(failures, fmt.Errorf("%s: %w", source.name, err))
	}
	if len(failures) == 0 {
		return Quote{}, ErrUnsupported
	}
	return Quote{}, errors.Join(failures...)
}
