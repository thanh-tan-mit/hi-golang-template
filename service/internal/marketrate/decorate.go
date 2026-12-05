package marketrate

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/thanh-tan-mit/hi-golang-template/kit/resilience"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/constants"
)

type loggingSource struct {
	name   string
	next   Source
	logger *slog.Logger
}

func (s loggingSource) Quote(ctx context.Context, pair Pair) (Quote, error) {
	started := time.Now()
	quote, err := s.next.Quote(ctx, pair)
	s.logger.InfoContext(ctx, "rate quote",
		"provider", s.name, "base", pair.Base, "quote", pair.Quote,
		"ok", err == nil, "duration_ms", time.Since(started).Milliseconds())
	return quote, err
}

type breakerSource struct {
	next    Source
	breaker *resilience.Breaker
}

func (s breakerSource) Quote(ctx context.Context, pair Pair) (Quote, error) {
	var quote Quote
	unsupported := false
	err := s.breaker.Do(ctx, func(ctx context.Context) error {
		var callErr error
		quote, callErr = s.next.Quote(ctx, pair)
		if errors.Is(callErr, ErrUnsupported) {
			unsupported = true
			return nil
		}
		return callErr
	})
	if unsupported {
		return Quote{}, ErrUnsupported
	}
	if err != nil {
		return Quote{}, err
	}
	return quote, nil
}

type cacheItem struct {
	quote   Quote
	expires time.Time
}

type cacheSource struct {
	next    Source
	ttl     time.Duration
	timeout time.Duration
	now     func() time.Time
	mu      sync.Mutex
	items   map[string]cacheItem
	group   singleflight.Group
}

func newCache(next Source, ttl, timeout time.Duration) Source {
	if ttl <= 0 {
		return next
	}
	if timeout <= 0 {
		timeout = constants.DefaultFetchTimeout
	}
	return &cacheSource{next: next, ttl: ttl, timeout: timeout, now: time.Now, items: map[string]cacheItem{}}
}

func (s *cacheSource) Quote(ctx context.Context, pair Pair) (Quote, error) {
	key := pair.Base + "/" + pair.Quote
	if quote, ok := s.lookup(key); ok {
		return quote, nil
	}
	// Do shares the first caller's context, so a cancelled caller fails everyone
	// waiting on the same pair. DoChan lets this caller wait on its own ctx
	// while the fetch uses a detached timeout.
	ch := s.group.DoChan(key, func() (any, error) {
		if quote, ok := s.lookup(key); ok {
			return quote, nil
		}
		fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.timeout)
		defer cancel()
		quote, err := s.next.Quote(fetchCtx, pair)
		if err != nil {
			return Quote{}, err
		}
		s.mu.Lock()
		s.items[key] = cacheItem{quote: quote, expires: s.now().Add(s.ttl)}
		s.mu.Unlock()
		return quote, nil
	})
	select {
	case <-ctx.Done():
		return Quote{}, ctx.Err()
	case result := <-ch:
		if result.Err != nil {
			return Quote{}, result.Err
		}
		quote, _ := result.Val.(Quote)
		return quote, nil
	}
}

func (s *cacheSource) lookup(key string) (Quote, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[key]
	if !ok || !s.now().Before(item.expires) {
		return Quote{}, false
	}
	return item.quote, true
}
