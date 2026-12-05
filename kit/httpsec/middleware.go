// Package httpsec hardens any http.Handler, so it works with net/http, Gin or
// chi: wrap the whole router once.
package httpsec

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"runtime/debug"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/httpjson"
)

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// Middleware decorates a handler.
type Middleware func(http.Handler) http.Handler

// Chain wraps handler so that the first middleware runs first.
func Chain(handler http.Handler, middlewares ...Middleware) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		handler = middlewares[i](handler)
	}
	return handler
}

// SetSecurityHeaders adds the standard response headers.
func SetSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for name, value := range securityHeaders {
			w.Header().Set(name, value)
		}
		next.ServeHTTP(w, r)
	})
}

type requestIDKey struct{}

// AssignRequestID keeps a well formed incoming id, otherwise makes one. The
// format check prevents log injection.
func AssignRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(httpjson.HeaderRequestID)
		if len(id) > maxRequestIDLength || !requestIDPattern.MatchString(id) {
			id = rand.Text()
		}
		w.Header().Set(httpjson.HeaderRequestID, id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}

// RequestIDFrom returns the id set by AssignRequestID.
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(status int) {
	if s.status == 0 {
		s.status = status
	}
	s.ResponseWriter.WriteHeader(status)
}

func (s *statusRecorder) Write(body []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(body)
}

// Unwrap lets http.ResponseController reach Flush and Hijack.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// LogAccess records one line per request and turns panics into a 500. The query
// string is not logged because it may carry secrets.
func LogAccess(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()
			recorder := &statusRecorder{ResponseWriter: w}
			defer func() {
				if recovered := recover(); recovered != nil {
					// http.Server panics ErrAbortHandler to abort the request.
					// errors.Is still matches it if a wrapper is panicked.
					if err, ok := recovered.(error); ok && errors.Is(err, http.ErrAbortHandler) {
						panic(recovered)
					}
					log.ErrorContext(r.Context(), "panic", "value", fmt.Sprint(recovered), "stack", string(debug.Stack()))
					if recorder.status == 0 {
						httpjson.WriteError(recorder, r, log, fmt.Errorf("panic: %v", recovered))
					}
				}
				log.InfoContext(r.Context(), "http request",
					"method", r.Method, "path", r.URL.Path, "status", max(recorder.status, http.StatusOK),
					"duration_ms", time.Since(started).Milliseconds(), "request_id", RequestIDFrom(r.Context()))
			}()
			next.ServeHTTP(recorder, r)
		})
	}
}

// LimitBody rejects request bodies larger than limit bytes.
func LimitBody(limit int64) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			next.ServeHTTP(w, r)
		})
	}
}
