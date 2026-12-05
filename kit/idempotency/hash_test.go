package idempotency

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestNewScope(t *testing.T) {
	scope, err := NewScope("user-1", "order.create")
	sum := sha256.Sum256([]byte("user-1"))
	want := hex.EncodeToString(sum[:]) + ":order.create"
	if err != nil || scope != want {
		t.Fatalf("scope = %q, %v", scope, err)
	}
	spiffe, err := NewScope("spiffe://prod/billing", "order.create")
	if err != nil || !strings.HasSuffix(spiffe, ":order.create") || strings.Contains(spiffe, "spiffe") {
		t.Fatalf("spiffe scope = %q, %v", spiffe, err)
	}
	again, err := NewScope("spiffe://prod/billing", "order.create")
	if err != nil || again != spiffe {
		t.Fatalf("spiffe scope changed: %q %v", again, err)
	}
	longCaller := strings.Repeat("a", 10_000)
	if _, err := NewScope(longCaller, "order.create"); err != nil {
		t.Fatalf("long caller: %v", err)
	}
	for _, pair := range [][2]string{{"", "op"}, {"user", ""}, {"user", "order create"}, {"user", "a:b"}} {
		if _, err := NewScope(pair[0], pair[1]); err == nil {
			t.Fatalf("accepted %q %q", pair[0], pair[1])
		}
	}
}

func TestHashBodyChangesWithBytes(t *testing.T) {
	left := HashBody([]byte(`{"amount":"10"}`))
	right := HashBody([]byte(`{"amount":"11"}`))
	if bytes.Equal(left, right) || len(left) != hashBytes {
		t.Fatalf("hash = %x", left)
	}
}
