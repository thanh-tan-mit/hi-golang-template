package resilience

import "time"

// Config of a Breaker. FailureThreshold is consecutive failures in the closed
// state. OpenFor is how long new calls are rejected before one trial.
type Config struct {
	FailureThreshold int
	OpenFor          time.Duration
}
