package marketrate

import (
	"context"

	"golang.org/x/sync/errgroup"
)

// Quote prices one pair through the fallback chain.
func (q Quotes) Quote(ctx context.Context, pair Pair) (Quote, error) {
	return q.chain.Quote(ctx, pair)
}

// Board prices every pair with a bounded number of concurrent calls. One
// failure does not cancel the others: a board is useful when it is partial.
func (q Quotes) Board(ctx context.Context, pairs []Pair) []BoardResult {
	results := make([]BoardResult, len(pairs))
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(q.limit)
	for i, pair := range pairs {
		group.Go(func() error {
			quote, err := q.chain.Quote(ctx, pair)
			results[i] = BoardResult{Pair: pair, Quote: quote, Err: err}
			return nil
		})
	}
	_ = group.Wait()
	return results
}
