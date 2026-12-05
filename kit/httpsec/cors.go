package httpsec

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
	"github.com/thanh-tan-mit/hi-golang-template/kit/httpjson"
)

// NewCORS answers browsers from an exact allow list. Wildcards are refused.
func NewCORS(cfg CORSConfig) (Middleware, error) {
	for _, origin := range cfg.AllowedOrigins {
		if strings.Contains(origin, "*") || origin == "null" {
			return nil, errors.New("httpsec: list exact origins, not " + origin)
		}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Add("Vary", headerOrigin)
			origin := r.Header.Get(headerOrigin)
			if !slices.Contains(cfg.AllowedOrigins, origin) {
				next.ServeHTTP(w, r)
				return
			}
			header := w.Header()
			header.Set("Access-Control-Allow-Origin", origin)
			if cfg.IsCredentialsAllowed {
				header.Set("Access-Control-Allow-Credentials", "true")
			}
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				header.Set("Access-Control-Allow-Methods", strings.Join(cfg.AllowedMethods, ", "))
				header.Set("Access-Control-Allow-Headers", strings.Join(cfg.AllowedHeaders, ", "))
				header.Set("Access-Control-Max-Age", strconv.Itoa(int(cfg.MaxAge.Seconds())))
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}

// NewCSRFProtection rejects cross origin state changing browser requests. It is
// required wherever a cookie authenticates the caller.
func NewCSRFProtection(log *slog.Logger, trustedOrigins ...string) (Middleware, error) {
	protection := http.NewCrossOriginProtection()
	for _, origin := range trustedOrigins {
		if err := protection.AddTrustedOrigin(origin); err != nil {
			return nil, err
		}
	}
	denied := apperr.NewError(apperr.KindForbidden, codeCrossOrigin, "cross origin request rejected")
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpjson.WriteError(w, r, log, denied)
	}))
	return protection.Handler, nil
}
