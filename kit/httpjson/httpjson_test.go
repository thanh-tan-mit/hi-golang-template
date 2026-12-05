package httpjson

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
)

func TestWriteErrorHidesInternals(t *testing.T) {
	response := httptest.NewRecorder()

	WriteError(response, httptest.NewRequest(http.MethodGet, "/", nil), slog.New(slog.DiscardHandler),
		errors.New("Error 1062: Duplicate entry 'secret@x.com'"))

	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "secret") {
		t.Fatalf("%d %s", response.Code, response.Body)
	}
}

func TestEveryKindHasAStatus(t *testing.T) {
	for kind := apperr.KindInternal; kind <= apperr.KindTimeout; kind++ {
		if statusByKind[kind] == 0 {
			t.Errorf("kind %d has no status", kind)
		}
	}
}

func TestDecodeJSONIsStrict(t *testing.T) {
	cases := map[string]struct {
		contentType, body string
		want              int
	}{
		"ok":            {"application/json; charset=utf-8", `{"name":"a"}`, 0},
		"content type":  {"text/plain", `{"name":"a"}`, http.StatusUnsupportedMediaType},
		"unknown field": {"application/json", `{"name":"a","isAdmin":true}`, http.StatusBadRequest},
		"trailing data": {"application/json", `{"name":"a"}{}`, http.StatusBadRequest},
		"too large":     {"application/json", `{"name":"` + strings.Repeat("a", 100) + `"}`, http.StatusRequestEntityTooLarge},
	}
	for name, tc := range cases {
		request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
		request.Header.Set("Content-Type", tc.contentType)
		var target struct {
			Name string `json:"name"`
		}
		err := DecodeJSON(httptest.NewRecorder(), request, 64, &target)
		got := 0
		if err != nil {
			got = StatusOf(err)
		}
		if got != tc.want {
			t.Errorf("%s: status = %d, want %d (%v)", name, got, tc.want, err)
		}
	}
}
