package bootstrap

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/golang-jwt/jwt/v5"
	"github.com/shopspring/decimal"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
	"github.com/thanh-tan-mit/hi-golang-template/kit/auth/oidcauth"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/config"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/domain"
)

func TestOIDCGrantPassesTheOrderRouter(t *testing.T) {
	provider := startOIDCProvider(t)
	token := provider.sign(t, jwt.MapClaims{
		"iss": provider.url, "aud": "orders-api", "sub": "123",
		"email": "alice@example.com", "email_verified": true,
		"exp": time.Now().Add(time.Minute).Unix(), "roles": []string{"admin"},
	})
	owner, err := (auth.Principal{Issuer: provider.url, Subject: "123"}).CallerID()
	if err != nil {
		t.Fatal(err)
	}
	stored := domain.Order{
		ID: "o1", OwnerID: owner, BaseCurrency: "USD", QuoteCurrency: "VND",
		AmountBase: decimal.NewFromInt(1), Rate: decimal.NewFromInt(2), AmountQuote: decimal.NewFromInt(2),
		RateSource: "fake", Status: domain.StatusCreated,
	}
	for _, tc := range []struct {
		name   string
		scopes []string
		want   int
	}{
		{name: "mapped read scope", scopes: []string{"orders:read"}, want: http.StatusOK},
		{name: "mapped write scope only", scopes: []string{"orders:write"}, want: http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			verifier, err := oidcauth.NewVerifier(context.Background(), oidcauth.Config{
				Issuer: provider.url, Audience: "orders-api",
				Identities: []oidcauth.Identity{{
					Email: "alice@example.com", Scopes: tc.scopes, Roles: []string{"customer"},
				}},
			})
			if err != nil {
				t.Fatal(err)
			}
			handler, err := newHandler(slog.New(slog.DiscardHandler), nil, config.Settings{
				ServiceName:        "orders",
				RateLimitPerSecond: config.DefaultRateLimitRPS,
				RateLimitBurst:     config.DefaultRateLimitBurst,
			}, authenticators{callers: auth.NewBearerAuthenticator(verifier)}, order.CreateOrder{}, order.GetOrder{Orders: stubOrders{order: stored}}, order.CancelOrder{}, marketrate.Quotes{})
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodGet, "/v1/orders/o1", nil)
			request.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Fatalf("status = %d body %s", response.Code, response.Body.String())
			}
		})
	}
}

type stubOrders struct{ order domain.Order }

func (s stubOrders) FindOrder(context.Context, string) (domain.Order, error) {
	return s.order, nil
}

type oidcProvider struct {
	url string
	key *rsa.PrivateKey
}

func startOIDCProvider(t *testing.T) oidcProvider {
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
	return oidcProvider{url: server.URL, key: key}
}

func (p oidcProvider) sign(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "k1"
	raw, err := token.SignedString(p.key)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
