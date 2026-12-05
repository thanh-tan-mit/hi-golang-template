// Package lifecycle runs the components of a process and shuts them down together.
package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"
)

// Run starts every component and blocks until ctx is cancelled, a signal
// arrives or one component exits. Components are then stopped in reverse order.
func Run(ctx context.Context, log *slog.Logger, timeout time.Duration, components ...Component) error {
	if timeout <= 0 {
		timeout = defaultShutdownTimeout
	}
	ctx, stopSignals := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Components keep their context during Stop so in-flight work can finish.
	runCtx, cancelRun := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelRun()

	var group errgroup.Group
	for _, component := range components {
		group.Go(func() error {
			defer cancel()
			log.InfoContext(ctx, "component started", "component", component.Name)
			if err := component.Start(runCtx); err != nil && !errors.Is(err, context.Canceled) {
				return fmt.Errorf("%s: %w", component.Name, err)
			}
			return nil
		})
	}

	<-ctx.Done()
	stopSignals()
	stopErr := stopComponents(log, timeout, components)
	cancelRun()

	done := make(chan error, 1)
	go func() { done <- group.Wait() }()
	// Stop the timer if Wait returns first so shutdown does not leave it armed.
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		return errors.Join(err, stopErr)
	case <-timer.C:
		return errors.Join(errors.New("shutdown timed out"), stopErr)
	}
}

func stopComponents(log *slog.Logger, timeout time.Duration, components []Component) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var errs []error
	for i := len(components) - 1; i >= 0; i-- {
		component := components[i]
		if component.Stop == nil {
			continue
		}
		log.InfoContext(ctx, "component stopping", "component", component.Name)
		if err := component.Stop(ctx); err != nil {
			errs = append(errs, fmt.Errorf("stop %s: %w", component.Name, err))
		}
	}
	return errors.Join(errs...)
}
