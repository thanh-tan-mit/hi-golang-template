// Package httpserver runs an http.Server with safe timeouts and health probes.
package httpserver

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"net/http"

	"github.com/thanh-tan-mit/hi-golang-template/kit/httpjson"
	"github.com/thanh-tan-mit/hi-golang-template/kit/lifecycle"
)

// New returns a lifecycle component serving handler on address. tlsConfig may
// be nil when TLS is terminated in front of the service.
func New(address string, handler http.Handler, tlsConfig *tls.Config) lifecycle.Component {
	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		TLSConfig:         tlsConfig,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
	}
	return lifecycle.Component{
		Name: componentName,
		Start: func(ctx context.Context) error {
			server.BaseContext = func(net.Listener) context.Context { return ctx }
			var err error
			if tlsConfig != nil {
				err = server.ListenAndServeTLS("", "")
			} else {
				err = server.ListenAndServe()
			}
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		},
		Stop: server.Shutdown,
	}
}

// NewHealthHandler serves liveness, which never touches dependencies, and
// readiness, which runs every check. Failures are logged, not exposed.
func NewHealthHandler(log *slog.Logger, checks map[string]Check) (live, ready http.HandlerFunc) {
	live = func(w http.ResponseWriter, _ *http.Request) {
		httpjson.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
	ready = func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), checkTimeout)
		defer cancel()
		for name, check := range checks {
			if err := check(ctx); err != nil {
				log.ErrorContext(ctx, "readiness check failed", "check", name, "error", err)
				httpjson.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
				return
			}
		}
		httpjson.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
	return live, ready
}
