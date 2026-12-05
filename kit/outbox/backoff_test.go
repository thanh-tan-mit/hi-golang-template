package outbox

import (
	"testing"
	"time"
)

func TestBackoffGrowsThenCaps(t *testing.T) {
	base := 100 * time.Millisecond
	ceiling := 350 * time.Millisecond
	if got := Backoff(1, base, ceiling); got != base {
		t.Fatalf("attempt 1 = %s", got)
	}
	if got := Backoff(2, base, ceiling); got != 200*time.Millisecond {
		t.Fatalf("attempt 2 = %s", got)
	}
	if got := Backoff(8, base, ceiling); got != ceiling {
		t.Fatalf("capped = %s", got)
	}
	if got := Backoff(0, 0, 0); got != defaultBaseBackoff {
		t.Fatalf("defaults = %s", got)
	}
}
