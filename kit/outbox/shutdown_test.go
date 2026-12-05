package outbox

import (
	"strings"
	"testing"
	"time"
)

func TestShutdownBudgetCoversOnePublishAndTwoWrites(t *testing.T) {
	got := ShutdownBudget(Config{})
	want := defaultPublishTimeout + 2*defaultWriteTimeout
	if got != want {
		t.Fatalf("budget = %s, want %s", got, want)
	}
	if err := ValidateShutdown(want, Config{}); err == nil || !strings.Contains(err.Error(), "SHUTDOWN_TIMEOUT") {
		t.Fatalf("equal timeout: %v", err)
	}
	if err := ValidateShutdown(want+time.Second, Config{}); err != nil {
		t.Fatal(err)
	}
}
