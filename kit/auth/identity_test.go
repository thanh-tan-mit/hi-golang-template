package auth

import (
	"strings"
	"testing"
)

func TestCallerIDSeparatesIssuers(t *testing.T) {
	jwt := Principal{Issuer: "https://orders.local", Subject: "alice"}
	api := Principal{Issuer: IssuerAPIKey, Subject: "alice"}
	left, err := jwt.CallerID()
	if err != nil {
		t.Fatal(err)
	}
	right, err := api.CallerID()
	if err != nil {
		t.Fatal(err)
	}
	if left == right || len(left) != 64 || strings.ToLower(left) != left {
		t.Fatalf("ids %q %q", left, right)
	}
	again, err := jwt.CallerID()
	if err != nil || again != left {
		t.Fatalf("unstable %q %v", again, err)
	}
	for _, principal := range []Principal{{Subject: "alice"}, {Issuer: "https://orders.local"}, {}} {
		if _, err := principal.CallerID(); err == nil {
			t.Fatalf("accepted %+v", principal)
		}
	}
}
