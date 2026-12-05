package outbox

import "time"

const (
	StatusPending = "pending"
	StatusSending = "sending"
	StatusSent    = "sent"
	StatusDead    = "dead"
)

const (
	defaultBatchSize      = 16
	defaultLease          = 30 * time.Second
	defaultMaxAttempts    = 8
	defaultBaseBackoff    = 200 * time.Millisecond
	defaultMaxBackoff     = 2 * time.Minute
	defaultPollInterval   = time.Second
	defaultPublishTimeout = 10 * time.Second
	defaultWriteTimeout   = 5 * time.Second
)

const (
	defaultConsumer = "default"
)
