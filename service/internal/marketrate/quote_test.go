package marketrate

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/remote"
)

func TestFallbackSkipsUnsupported(t *testing.T) {
	var calls atomic.Int32
	chain := Chain{sources: []namedSource{
		{name: "first", source: sourceFunc(func(context.Context, Pair) (Quote, error) {
			calls.Add(1)
			return Quote{}, ErrUnsupported
		})},
		{name: "second", source: sourceFunc(func(context.Context, Pair) (Quote, error) {
			calls.Add(1)
			return Quote{Price: decimal.NewFromInt(3), Source: "second"}, nil
		})},
	}}
	quote, err := chain.Quote(context.Background(), Pair{Base: "USD", Quote: "VND"})
	if err != nil || quote.Source != "second" || calls.Load() != 2 {
		t.Fatalf("quote=%+v err=%v calls=%d", quote, err, calls.Load())
	}
}

func TestCacheAndSingleflight(t *testing.T) {
	var calls atomic.Int32
	cached := newCache(sourceFunc(func(context.Context, Pair) (Quote, error) {
		calls.Add(1)
		time.Sleep(30 * time.Millisecond)
		return Quote{Price: decimal.NewFromInt(9), Source: "origin"}, nil
	}), time.Minute, time.Second).(*cacheSource)
	start := make(chan struct{})
	errCh := make(chan error, 8)
	for range 8 {
		go func() {
			<-start
			quote, err := cached.Quote(context.Background(), Pair{Base: "USD", Quote: "VND"})
			if err != nil || !quote.Price.Equal(decimal.NewFromInt(9)) {
				errCh <- errors.New("bad quote")
				return
			}
			errCh <- nil
		}()
	}
	close(start)
	for range 8 {
		if err := <-errCh; err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("origin calls = %d", calls.Load())
	}
}

func TestCacheDoesNotCancelHealthyCaller(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	cached := newCache(sourceFunc(func(ctx context.Context, _ Pair) (Quote, error) {
		once.Do(func() { close(started) })
		select {
		case <-ctx.Done():
			return Quote{}, ctx.Err()
		case <-release:
			return Quote{Price: decimal.NewFromInt(4), Source: "ok"}, nil
		}
	}), time.Minute, time.Second).(*cacheSource)
	ctx1, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	quoteCh := make(chan Quote, 1)
	go func() {
		_, err := cached.Quote(ctx1, Pair{Base: "USD", Quote: "VND"})
		errCh <- err
	}()
	go func() {
		quote, err := cached.Quote(context.Background(), Pair{Base: "USD", Quote: "VND"})
		if err != nil {
			errCh <- err
			return
		}
		quoteCh <- quote
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("fetch did not start")
	}
	cancel()
	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("caller 1: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled caller did not return")
	}
	close(release)
	select {
	case quote := <-quoteCh:
		if !quote.Price.Equal(decimal.NewFromInt(4)) {
			t.Fatalf("caller 2: %+v", quote)
		}
	case err := <-errCh:
		t.Fatal(err)
	case <-time.After(time.Second):
		t.Fatal("healthy caller did not return")
	}
}

func TestBoardFansOut(t *testing.T) {
	quotes := Quotes{
		limit: 1,
		chain: Chain{sources: []namedSource{{name: "only", source: sourceFunc(func(_ context.Context, pair Pair) (Quote, error) {
			return Quote{Pair: pair, Price: decimal.NewFromInt(1), Source: "only"}, nil
		})}}},
	}
	results := quotes.Board(context.Background(), []Pair{{Base: "BTC", Quote: "USD"}, {Base: "USD", Quote: "VND"}})
	if len(results) != 2 || results[0].Err != nil || results[1].Quote.Pair.Quote != "VND" {
		t.Fatalf("results = %+v", results)
	}
}

func TestNewQuotesSkipsUnsupportedInOrder(t *testing.T) {
	var calls atomic.Int32
	quotes, err := NewQuotes(Config{}, slog.New(slog.DiscardHandler), []Provider{
		{Name: "first", Source: sourceFunc(func(context.Context, Pair) (Quote, error) {
			calls.Add(1)
			return Quote{}, ErrUnsupported
		})},
		{Name: "second", Source: sourceFunc(func(context.Context, Pair) (Quote, error) {
			calls.Add(1)
			return Quote{Price: decimal.NewFromInt(3), Source: "second"}, nil
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	quote, err := quotes.Quote(context.Background(), Pair{Base: "USD", Quote: "VND"})
	if err != nil || quote.Source != "second" || calls.Load() != 2 {
		t.Fatalf("quote=%+v err=%v calls=%d", quote, err, calls.Load())
	}
}

func TestGetJSONRejectsOtherHosts(t *testing.T) {
	requestURL := "https://example.com/price"
	err := remote.GetJSON(context.Background(), scripted(http.StatusOK, `{}`), requestURL, &struct{}{})
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("err = %v", err)
	}
}

func scripted(status int, body string) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: status,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     make(http.Header),
			Request:    r,
		}, nil
	})}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type sourceFunc func(context.Context, Pair) (Quote, error)

func (f sourceFunc) Quote(ctx context.Context, pair Pair) (Quote, error) { return f(ctx, pair) }
