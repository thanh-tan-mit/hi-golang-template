package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type stubVerifier struct{ subject string }

func (s stubVerifier) VerifyToken(context.Context, string) (Principal, error) {
	return Principal{Subject: s.subject}, nil
}

func TestChainStopsOnBadCredential(t *testing.T) {
	isFallbackCalled := false
	chain := NewChain(
		AuthenticatorFunc(func(*http.Request) (Principal, error) { return Principal{}, ErrUnauthenticated }),
		AuthenticatorFunc(func(*http.Request) (Principal, error) {
			isFallbackCalled = true
			return Principal{Subject: "anonymous"}, nil
		}),
	)

	_, err := chain.Authenticate(httptest.NewRequest(http.MethodGet, "/", nil))

	if !errors.Is(err, ErrUnauthenticated) || isFallbackCalled {
		t.Fatalf("err = %v, fallback = %v", err, isFallbackCalled)
	}
}

func TestChainWithoutCredentialsFailsClosed(t *testing.T) {
	for name, chain := range map[string]Authenticator{
		"empty":  NewChain(),
		"bearer": NewChain(NewBearerAuthenticator(stubVerifier{})),
	} {
		if _, err := chain.Authenticate(httptest.NewRequest(http.MethodGet, "/", nil)); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestParseBearerHeader(t *testing.T) {
	cases := map[string]struct {
		values []string
		want   error
	}{
		"ok":           {[]string{"Bearer abc"}, nil},
		"other scheme": {[]string{"Basic abc"}, ErrNoCredentials},
		"no header":    {nil, ErrNoCredentials},
		"empty token":  {[]string{"Bearer "}, ErrUnauthenticated},
		"two headers":  {[]string{"Bearer a", "Bearer b"}, ErrUnauthenticated},
		"extra part":   {[]string{"Bearer a b"}, ErrUnauthenticated},
	}
	for name, tc := range cases {
		if _, err := ParseBearerHeader(tc.values); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
}

func TestAuthorizeRequiresPrincipalAndPolicy(t *testing.T) {
	ctx := WithPrincipal(context.Background(), Principal{Scopes: []string{"orders:read"}, Roles: []string{"broker"}})

	if err := Authorize(context.Background()); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("anonymous: %v", err)
	}
	if err := Authorize(ctx, RequireScopes("orders:read"), RequireAnyRole("admin", "broker")); err != nil {
		t.Errorf("allowed: %v", err)
	}
	for name, policy := range map[string]Policy{
		"missing scope":    RequireScopes("orders:write"),
		"missing role":     RequireAnyRole("admin"),
		"empty scope list": RequireScopes(),
		"empty role list":  RequireAnyRole(),
	} {
		if err := Authorize(ctx, policy); !errors.Is(err, ErrForbidden) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestIssuerRouterSelectsByIssuer(t *testing.T) {
	router := IssuerRouter{"a": stubVerifier{"from-a"}}
	token := func(issuer string) string {
		return "e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"`+issuer+`"}`)) + ".sig"
	}

	principal, err := router.VerifyToken(context.Background(), token("a"))
	if err != nil || principal.Subject != "from-a" {
		t.Fatalf("%v %v", principal, err)
	}
	for _, bad := range []string{token("b"), "garbage"} {
		if _, err := router.VerifyToken(context.Background(), bad); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
