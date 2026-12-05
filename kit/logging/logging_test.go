package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func decodeLine(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("invalid json %q: %v", buf.String(), err)
	}
	return line
}

func TestSensitiveAttributesAreRedacted(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, Config{Service: "orders"})

	log.Info("login", "Password", "hunter2", slog.Group("http", "authorization", "Bearer abc"))

	line := decodeLine(t, &buf)
	if line["Password"] != redactedValue {
		t.Errorf("password = %v", line["Password"])
	}
	if got := line["http"].(map[string]any)["authorization"]; got != redactedValue {
		t.Errorf("authorization = %v", got)
	}
	if line["service"] != "orders" {
		t.Errorf("service = %v", line["service"])
	}
}

func TestGCPFormatCorrelatesTrace(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, Config{Format: FormatGCP, GCPProjectID: "demo"})
	span := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2}})
	ctx := trace.ContextWithSpanContext(context.Background(), span)

	log.With("k", "v").WarnContext(ctx, "slow")

	line := decodeLine(t, &buf)
	if line[keyGCPSeverity] != "WARNING" || line[keyGCPMessage] != "slow" {
		t.Errorf("line = %v", line)
	}
	if line[keyGCPTrace] != "projects/demo/traces/"+span.TraceID().String() {
		t.Errorf("trace = %v", line[keyGCPTrace])
	}
}
