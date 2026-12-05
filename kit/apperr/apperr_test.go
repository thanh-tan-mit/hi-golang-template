package apperr

import (
	"errors"
	"fmt"
	"testing"
)

func TestSentinelSurvivesWrapping(t *testing.T) {
	notFound := NewError(KindNotFound, "order_not_found", "order not found")
	cause := errors.New("sql: no rows")
	wrapped := fmt.Errorf("get order: %w", notFound.WithCause(cause))

	if !errors.Is(wrapped, notFound) {
		t.Fatal("wrapped error must match its sentinel")
	}
	if !errors.Is(wrapped, cause) {
		t.Fatal("cause must stay reachable")
	}
	if notFound.Unwrap() != nil {
		t.Fatal("WithCause must not mutate the sentinel")
	}
}

func TestUnknownErrorHidesDetails(t *testing.T) {
	got := ParseError(errors.New("dial tcp 10.0.0.1:3306: refused"))

	if got.Kind != KindInternal || got.Message != messageInternal {
		t.Fatalf("got %+v", got)
	}
	if IsKind(nil, KindInternal) {
		t.Fatal("nil has no kind")
	}
}
