package telemetry

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/thanh-tan-mit/hi-golang-template/kit/logging"
)

func TestTraceIsPropagated(t *testing.T) {
	shutdown, err := Setup(context.Background(), Config{Service: "t", SampleRatio: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })
	var traceparent string
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		traceparent = r.Header.Get("Traceparent")
	}))
	t.Cleanup(server.Close)

	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := InstrumentClient(&http.Client{}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()

	if traceparent == "" {
		t.Fatal("no traceparent header")
	}
}

func TestInstrumentHandlerPutsTraceIDOnLogs(t *testing.T) {
	shutdown, err := Setup(context.Background(), Config{Service: "t", SampleRatio: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })
	var buf bytes.Buffer
	log := logging.New(&buf, logging.Config{Service: "t"})
	handler := InstrumentHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.InfoContext(r.Context(), "hit")
		w.WriteHeader(http.StatusNoContent)
	}), "api")
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent || !strings.Contains(buf.String(), "trace_id") {
		t.Fatalf("status=%d log=%s", response.Code, buf.String())
	}
}
