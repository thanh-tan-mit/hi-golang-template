package signature

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

var secret = []byte("0123456789abcdef0123456789abcdef")

type secrets map[string][]byte

func (s secrets) FindSecret(_ context.Context, id string) ([]byte, error) {
	value, ok := s[id]
	if !ok {
		return nil, ErrSecretNotFound
	}
	return value, nil
}

func newAuthenticator(t *testing.T) auth.Authenticator {
	t.Helper()
	authenticator, err := NewAuthenticator(Config{Audience: "orders"}, secrets{"k1": secret}, NewMemoryNonceStore(100))
	if err != nil {
		t.Fatal(err)
	}
	return authenticator
}

func signed(t *testing.T, audience, body string) *http.Request {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/hooks/pay?x=1", strings.NewReader(body))
	if err := SignRequest(request, Credential{KeyID: "k1", Secret: secret, Audience: audience}); err != nil {
		t.Fatal(err)
	}
	return request
}

func TestSignedRequestPassesOnceAndKeepsBody(t *testing.T) {
	authenticator := newAuthenticator(t)
	request := signed(t, "orders", `{"amount":"10"}`)

	principal, err := authenticator.Authenticate(request)
	if err != nil || principal.Subject != "k1" {
		t.Fatalf("%+v %v", principal, err)
	}
	body, _ := io.ReadAll(request.Body)
	if string(body) != `{"amount":"10"}` {
		t.Fatalf("body = %q", body)
	}

	request.Body = io.NopCloser(strings.NewReader(string(body)))
	if _, err := authenticator.Authenticate(request); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("replay accepted: %v", err)
	}
}

func TestTamperedRequestsAreRejected(t *testing.T) {
	cases := map[string]func(*http.Request){
		"body":   func(r *http.Request) { r.Body = io.NopCloser(strings.NewReader(`{"amount":"1000"}`)) },
		"path":   func(r *http.Request) { r.URL.Path = "/hooks/refund" },
		"query":  func(r *http.Request) { r.URL.RawQuery = "x=2" },
		"method": func(r *http.Request) { r.Method = http.MethodPut },
		"nonce":  func(r *http.Request) { r.Header.Set(HeaderNonce, strings.Repeat("a", 26)) },
		"key id": func(r *http.Request) { r.Header.Set(HeaderKeyID, "k2") },
		"stale": func(r *http.Request) {
			r.Header.Set(HeaderTimestamp, strconv.FormatInt(time.Now().Add(-time.Hour).Unix(), 10))
		},
	}
	for name, tamper := range cases {
		request := signed(t, "orders", `{"amount":"10"}`)
		tamper(request)
		if _, err := newAuthenticator(t).Authenticate(request); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := newAuthenticator(t).Authenticate(signed(t, "billing", "{}")); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Errorf("other audience: err = %v", err)
	}
}

func TestFullNonceStoreFailsClosed(t *testing.T) {
	store := NewMemoryNonceStore(1)
	if isNew, err := store.SaveNonce(context.Background(), "a", time.Minute); !isNew || err != nil {
		t.Fatal(isNew, err)
	}
	if isNew, err := store.SaveNonce(context.Background(), "b", time.Minute); isNew || err == nil {
		t.Fatal("store must refuse when full")
	}
}
