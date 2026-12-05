package outbox

import (
	"context"
	"time"
)

// Event is one message. ID is chosen by the caller and never changes, including
// across Redrive, so a consumer can dedupe on it.
type Event struct {
	ID            string
	AggregateType string
	AggregateID   string
	Type          string
	Payload       []byte
	// CreatedAt is the application timestamp stored for audit. Order inside an
	// aggregate comes from the database sequence, not from this clock.
	CreatedAt time.Time
}

// Config of a Relay. Zero values receive the defaults in constants.go.
type Config struct {
	BatchSize    int
	Lease        time.Duration
	MaxAttempts  int
	BaseBackoff  time.Duration
	MaxBackoff   time.Duration
	PollInterval time.Duration
	// PublishTimeout bounds one Publish call. The relay stops a batch once the
	// claim lease would run out and releases every claimed event not yet published.
	PublishTimeout time.Duration
	// WriteTimeout bounds MarkSent, Reschedule and Release. Those writes do not
	// use the caller's context, so a shutdown after a successful publish still
	// records it, and a cancelled batch still returns its unsent rows.
	WriteTimeout time.Duration
}

// Publisher delivers one event outside any database transaction.
type Publisher interface {
	Publish(ctx context.Context, event Event) error
}
