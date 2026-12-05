package lifecycle

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"
)

var discard = slog.New(slog.DiscardHandler)

func blockUntilDone(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

func TestFailureStopsEveryComponentInReverseOrder(t *testing.T) {
	boom := errors.New("boom")
	var stopped []string
	record := func(name string) func(context.Context) error {
		return func(context.Context) error {
			stopped = append(stopped, name)
			return nil
		}
	}

	err := Run(context.Background(), discard, time.Second,
		Component{Name: "db", Start: blockUntilDone, Stop: record("db")},
		Component{Name: "http", Start: blockUntilDone, Stop: record("http")},
		Component{Name: "worker", Start: func(context.Context) error { return boom }},
	)

	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if len(stopped) != 2 || stopped[0] != "http" || stopped[1] != "db" {
		t.Fatalf("stop order = %v", stopped)
	}
}

func TestCancelIsACleanExit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := Run(ctx, discard, time.Second, Component{Name: "w", Start: blockUntilDone}); err != nil {
		t.Fatal(err)
	}
}

func TestComponentKeepsItsContextWhileDraining(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	release := make(chan struct{})
	var errDuringStop error
	var runCtx context.Context
	started := make(chan struct{})

	component := Component{
		Name: "server",
		Start: func(c context.Context) error {
			runCtx = c
			close(started)
			<-release
			return nil
		},
		Stop: func(context.Context) error {
			errDuringStop = runCtx.Err()
			close(release)
			return nil
		},
	}
	go func() {
		<-started
		cancel()
	}()

	if err := Run(ctx, discard, time.Second, component); err != nil {
		t.Fatal(err)
	}
	if errDuringStop != nil {
		t.Fatalf("context cancelled before drain: %v", errDuringStop)
	}
}

func TestStuckComponentTimesOut(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	release := make(chan struct{})
	defer close(release)

	err := Run(ctx, discard, 20*time.Millisecond, Component{
		Name:  "stuck",
		Start: func(context.Context) error { <-release; return nil },
	})

	if err == nil {
		t.Fatal("expected timeout error")
	}
}
