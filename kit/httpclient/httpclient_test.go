package httpclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
)

func flakyServer(t *testing.T, failures int32) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	calls := new(atomic.Int32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if calls.Add(1) <= failures {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	return server, calls
}

func send(t *testing.T, client *http.Client, method, url, key string) (*http.Response, error) {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), method, url, strings.NewReader("payload"))
	if err != nil {
		t.Fatal(err)
	}
	if key != "" {
		request.Header.Set(HeaderIdempotencyKey, key)
	}
	response, err := client.Do(request)
	if err == nil {
		t.Cleanup(func() { _ = response.Body.Close() })
	}
	return response, err
}

func TestWritesAreRetriedOnlyWithIdempotencyKey(t *testing.T) {
	for key, wantCalls := range map[string]int32{"": 1, "k-1": 3} {
		server, calls := flakyServer(t, 2)
		response, err := send(t, New(Config{MaxRetries: 3}), http.MethodPost, server.URL, key)
		if err != nil {
			t.Fatal(err)
		}
		if calls.Load() != wantCalls {
			t.Errorf("key %q: %d calls, want %d", key, calls.Load(), wantCalls)
		}
		if key != "" {
			if body, _ := io.ReadAll(response.Body); string(body) != "payload" {
				t.Errorf("body not replayed: %q", body)
			}
		}
	}
}

func TestSSRFGuardBlocksInternalTargets(t *testing.T) {
	server, calls := flakyServer(t, 0)

	_, err := send(t, New(Config{IsPrivateNetworkBlocked: true, MaxRetries: 3}), http.MethodGet, server.URL, "")

	if !errors.Is(err, ErrBlockedAddress) || calls.Load() != 0 {
		t.Fatalf("err = %v, calls = %d", err, calls.Load())
	}
	for address, want := range map[string]bool{
		"8.8.8.8": true, "2606:4700::1111": true, "127.0.0.1": false, "10.1.2.3": false,
		"169.254.169.254": false, "100.64.0.1": false, "::1": false, "::ffff:192.168.0.1": false, "fd00::1": false,
	} {
		if got := isPublicAddress(netip.MustParseAddr(address)); got != want {
			t.Errorf("%s: public = %v", address, got)
		}
	}
}

func TestRedirectsAreNotFollowedByDefault(t *testing.T) {
	server := httptest.NewServer(http.RedirectHandler("/elsewhere", http.StatusFound))
	t.Cleanup(server.Close)

	response, err := send(t, New(Config{}), http.MethodGet, server.URL, "")

	if err != nil || response.StatusCode != http.StatusFound {
		t.Fatalf("%v %v", response, err)
	}
}

func TestTokenStaysOnItsHost(t *testing.T) {
	server, calls := flakyServer(t, 0)
	client := WithBearerToken(New(Config{}), "api.internal", func(context.Context) (string, error) { return "t", nil })

	if _, err := send(t, client, http.MethodGet, server.URL, ""); err == nil || calls.Load() != 0 {
		t.Fatalf("token sent to a foreign host: %v", err)
	}
}
