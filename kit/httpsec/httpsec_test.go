package httpsec

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/thanh-tan-mit/hi-golang-template/kit/httpjson"
)

var discard = slog.New(slog.DiscardHandler)

var ok = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

func serve(handler http.Handler, method string, headers map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "https://api.test/x", nil)
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestHeadersRequestIDAndPanic(t *testing.T) {
	handler := Chain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("db password=x") }),
		SetSecurityHeaders, AssignRequestID, LogAccess(discard))

	response := serve(handler, http.MethodGet, map[string]string{httpjson.HeaderRequestID: "bad\nid"})

	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "password") {
		t.Fatalf("%d %s", response.Code, response.Body)
	}
	if response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("security header missing")
	}
	if id := response.Header().Get(httpjson.HeaderRequestID); id == "" || strings.Contains(id, "bad") {
		t.Errorf("request id = %q", id)
	}
}

func TestCORSOnlyEchoesListedOrigins(t *testing.T) {
	if _, err := NewCORS(CORSConfig{AllowedOrigins: []string{"*"}}); err == nil {
		t.Fatal("wildcard accepted")
	}
	cors, err := NewCORS(CORSConfig{AllowedOrigins: []string{"https://app.test"}, IsCredentialsAllowed: true})
	if err != nil {
		t.Fatal(err)
	}
	for origin, want := range map[string]string{"https://app.test": "https://app.test", "https://evil.test": ""} {
		response := serve(cors(ok), http.MethodGet, map[string]string{"Origin": origin})
		if got := response.Header().Get("Access-Control-Allow-Origin"); got != want {
			t.Errorf("%s: allow origin = %q", origin, got)
		}
	}
}

func TestCSRFBlocksCrossSiteWrites(t *testing.T) {
	protect, err := NewCSRFProtection(discard)
	if err != nil {
		t.Fatal(err)
	}
	headers := map[string]string{"Sec-Fetch-Site": "cross-site"}

	if code := serve(protect(ok), http.MethodPost, headers).Code; code != http.StatusForbidden {
		t.Errorf("cross site POST = %d", code)
	}
	if code := serve(protect(ok), http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-origin"}).Code; code != http.StatusOK {
		t.Errorf("same origin POST = %d", code)
	}
}

func TestLimitRateAndBody(t *testing.T) {
	limiter := NewRateLimiter(RateLimitConfig{PerSecond: 0.001, Burst: 1, MaxKeys: 1})
	handler := LimitRate(discard, limiter, func(r *http.Request) string { return r.Header.Get("K") })(ok)

	for i, tc := range []struct {
		key  string
		want int
	}{{"a", 200}, {"a", 429}, {"b", 429}} {
		if got := serve(handler, http.MethodGet, map[string]string{"K": tc.key}).Code; got != tc.want {
			t.Errorf("call %d: %d, want %d", i, got, tc.want)
		}
	}

	var readErr error
	reader := LimitBody(4)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, readErr = io.ReadAll(r.Body)
	}))
	reader.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", strings.NewReader("12345")))
	if readErr == nil {
		t.Error("oversized body accepted")
	}
}

func TestLimitRateSkipsProbes(t *testing.T) {
	limiter := NewRateLimiter(RateLimitConfig{PerSecond: 0.001, Burst: 1, SkipPaths: []string{"/livez", "/readyz"}})
	handler := LimitRate(discard, limiter, func(*http.Request) string { return "same" })(ok)
	for _, path := range []string{"/livez", "/readyz", "/livez"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("%s = %d", path, response.Code)
		}
	}
	request := httptest.NewRequest(http.MethodGet, "/v1/orders", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("first api = %d", response.Code)
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("second api = %d", response.Code)
	}
}

func TestClientIPIgnoresSpoofedHeader(t *testing.T) {
	resolve := NewClientIPResolver(netip.MustParsePrefix("10.0.0.0/8"))
	cases := []struct{ peer, forwarded, want string }{
		{"203.0.113.9:1", "1.1.1.1", "203.0.113.9"},
		{"10.0.0.1:1", "6.6.6.6, 198.51.100.7, 10.0.0.2", "198.51.100.7"},
		{"10.0.0.1:1", "garbage", "10.0.0.1"},
	}
	for _, tc := range cases {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.RemoteAddr = tc.peer
		request.Header.Set("X-Forwarded-For", tc.forwarded)
		if got := resolve(request); got != tc.want {
			t.Errorf("%+v: got %s", tc, got)
		}
	}
}
