// Package logging builds a *slog.Logger with trace correlation and redaction.
// Services depend on *slog.Logger only, never on a wrapper type.
package logging

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"

	"go.opentelemetry.io/otel/trace"
)

// New returns a JSON logger. Use the *Context methods (InfoContext, ErrorContext)
// so that trace and span ids are attached.
func New(w io.Writer, cfg Config) *slog.Logger {
	opts := &slog.HandlerOptions{
		Level:       parseLevel(cfg.Level),
		ReplaceAttr: buildReplacer(cfg.Format),
	}
	handler := &traceHandler{Handler: slog.NewJSONHandler(w, opts), cfg: cfg}
	return slog.New(handler).With(keyService, cfg.Service)
}

func parseLevel(value string) slog.Level {
	var level slog.Level
	if err := level.UnmarshalText([]byte(value)); err != nil {
		return slog.LevelInfo
	}
	return level
}

func buildReplacer(format Format) func([]string, slog.Attr) slog.Attr {
	return func(groups []string, attr slog.Attr) slog.Attr {
		if slices.Contains(sensitiveKeys, strings.ToLower(attr.Key)) {
			return slog.String(attr.Key, redactedValue)
		}
		if format != FormatGCP || len(groups) > 0 {
			return attr
		}
		switch attr.Key {
		case slog.LevelKey:
			if level, ok := attr.Value.Any().(slog.Level); ok {
				return slog.String(keyGCPSeverity, formatSeverity(level))
			}
		case slog.MessageKey:
			attr.Key = keyGCPMessage
		}
		return attr
	}
}

func formatSeverity(level slog.Level) string {
	switch {
	case level >= slog.LevelError:
		return "ERROR"
	case level >= slog.LevelWarn:
		return "WARNING"
	case level >= slog.LevelInfo:
		return "INFO"
	default:
		return "DEBUG"
	}
}

type traceHandler struct {
	slog.Handler
	cfg Config
}

func (h *traceHandler) Handle(ctx context.Context, record slog.Record) error {
	span := trace.SpanContextFromContext(ctx)
	if span.IsValid() {
		if h.cfg.Format == FormatGCP && h.cfg.GCPProjectID != "" {
			record.AddAttrs(
				slog.String(keyGCPTrace, "projects/"+h.cfg.GCPProjectID+"/traces/"+span.TraceID().String()),
				slog.String(keyGCPSpan, span.SpanID().String()),
			)
		} else {
			record.AddAttrs(
				slog.String(keyTraceID, span.TraceID().String()),
				slog.String(keySpanID, span.SpanID().String()),
			)
		}
	}
	return h.Handler.Handle(ctx, record)
}

func (h *traceHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &traceHandler{Handler: h.Handler.WithAttrs(attrs), cfg: h.cfg}
}

func (h *traceHandler) WithGroup(name string) slog.Handler {
	return &traceHandler{Handler: h.Handler.WithGroup(name), cfg: h.cfg}
}
