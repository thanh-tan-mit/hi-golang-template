package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadinessHidesFailureDetails(t *testing.T) {
	live, ready := NewHealthHandler(slog.New(slog.DiscardHandler), map[string]Check{
		"db": func(context.Context) error { return errors.New("dial tcp 10.0.0.5:3306") },
	})
	for handler, want := range map[*http.HandlerFunc]int{&live: 200, &ready: 503} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
		if response.Code != want || strings.Contains(response.Body.String(), "10.0.0.5") {
			t.Errorf("%d %s", response.Code, response.Body)
		}
	}
}
