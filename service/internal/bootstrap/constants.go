package bootstrap

import "time"

const (
	maxBodyBytes         = 1 << 20
	cleanupInterval      = time.Minute
	cleanupBatch         = 500
	outboxRetention      = 24 * time.Hour
	webhookNonceCapacity = 10_000
)
