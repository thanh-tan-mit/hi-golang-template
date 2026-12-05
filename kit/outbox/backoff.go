package outbox

import "time"

// Backoff grows exponentially with the attempt count and stops at ceiling.
// Attempt 1 waits for base. The lease clock is the database; this duration is
// only the amount added to NOW(6).
func Backoff(attempt int, base, ceiling time.Duration) time.Duration {
	if base <= 0 {
		base = defaultBaseBackoff
	}
	if ceiling <= 0 {
		ceiling = defaultMaxBackoff
	}
	if ceiling < base {
		ceiling = base
	}
	if attempt < 1 {
		attempt = 1
	}
	delay := base
	for i := 1; i < attempt; i++ {
		if delay > ceiling/2 {
			return ceiling
		}
		delay *= 2
	}
	if delay > ceiling {
		return ceiling
	}
	return delay
}
