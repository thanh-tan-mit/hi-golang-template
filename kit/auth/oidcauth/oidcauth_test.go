package oidcauth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/golang-jwt/jwt/v5"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

type fakeProvider struct {
	url string
	key *rsa.PrivateKey
}

func startProvider(t *testing.T) fakeProvider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": server.URL, "jwks_uri": server.URL + "/keys"})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
			{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"},
		}})
	})
	return fakeProvider{url: server.URL, key: key}
}

func (p fakeProvider) sign(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "k1"
	raw, err := token.SignedString(p.key)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (p fakeProvider) claims(email string, isVerified bool, audience string) jwt.MapClaims {
	return jwt.MapClaims{
		"iss": p.url, "aud": audience, "sub": "123", "email": email, "email_verified": isVerified,
		"exp": time.Now().Add(time.Minute).Unix(), "roles": []string{"admin"},
	}
}

func TestOnlyAllowListedServiceAccountsPass(t *testing.T) {
	provider := startProvider(t)
	verifier, err := NewVerifier(context.Background(), Config{
		Issuer: provider.url, Audience: "orders", AllowedEmails: []string{"billing@x.iam"},
	})
	if err != nil {
		t.Fatal(err)
	}

	principal, err := verifier.VerifyToken(context.Background(), provider.sign(t, provider.claims("billing@x.iam", true, "orders")))
	if err != nil {
		t.Fatal(err)
	}
	if principal.Email != "billing@x.iam" || len(principal.Roles) != 0 {
		t.Fatalf("roles must not be trusted by default: %+v", principal)
	}
	for name, claims := range map[string]jwt.MapClaims{
		"stranger":         provider.claims("attacker@evil.iam", true, "orders"),
		"unverified email": provider.claims("billing@x.iam", false, "orders"),
		"wrong audience":   provider.claims("billing@x.iam", true, "other"),
	} {
		if _, err := verifier.VerifyToken(context.Background(), provider.sign(t, claims)); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestOpenAccessMustBeExplicit(t *testing.T) {
	provider := startProvider(t)

	if _, err := NewVerifier(context.Background(), Config{Issuer: provider.url, Audience: "a"}); err == nil {
		t.Fatal("verifier without allow list must be rejected")
	}
	verifier, err := NewVerifier(context.Background(), Config{
		Issuer: provider.url, Audience: "a", IsAnyIdentityAllowed: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := verifier.VerifyToken(context.Background(), provider.sign(t, provider.claims("u@x", true, "a")))
	if err != nil || principal.HasRole("admin") || len(principal.Scopes) != 0 {
		t.Fatalf("token claims must not grant access: %+v %v", principal, err)
	}
}

func TestScopesComeFromConfig(t *testing.T) {
	provider := startProvider(t)
	verifier, err := NewVerifier(context.Background(), Config{
		Issuer: provider.url, Audience: "orders",
		Identities: []Identity{{
			Email:  "billing@x.iam",
			Scopes: []string{"orders:read", "orders:write"},
			Roles:  []string{"customer"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	claims := provider.claims("billing@x.iam", true, "orders")
	delete(claims, "scope")
	principal, err := verifier.VerifyToken(context.Background(), provider.sign(t, claims))
	if err != nil {
		t.Fatal(err)
	}
	if !principal.HasScope("orders:read") || !principal.HasRole("customer") || principal.HasRole("admin") {
		t.Fatalf("%+v", principal)
	}
}
