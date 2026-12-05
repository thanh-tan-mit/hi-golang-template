// Package ginx adapts the framework independent kit to Gin. Global hardening
// stays in httpsec, wrapped around the whole engine.
package ginx

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
	"github.com/thanh-tan-mit/hi-golang-template/kit/httpjson"
)

// NewEngine returns a Gin engine with safe defaults. Gin trusts every proxy
// header out of the box; that is switched off here.
func NewEngine(log *slog.Logger) (*gin.Engine, error) {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	if err := engine.SetTrustedProxies(nil); err != nil {
		return nil, err
	}
	notFound := apperr.NewError(apperr.KindNotFound, codeRouteNotFound, messageRouteNotFound)
	engine.NoRoute(func(c *gin.Context) { WriteError(c, log, notFound) })
	return engine, nil
}

// WriteError sends the standard error body and stops the chain.
func WriteError(c *gin.Context, log *slog.Logger, err error) {
	httpjson.WriteError(c.Writer, c.Request, log, err)
	c.Abort()
}

// RequireAuth authenticates the caller, applies the policies and stores the
// principal on the request context for use cases.
func RequireAuth(log *slog.Logger, authenticator auth.Authenticator, policies ...auth.Policy) gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, err := authenticator.Authenticate(c.Request)
		if err != nil {
			WriteError(c, log, err)
			return
		}
		if _, err := principal.CallerID(); err != nil {
			WriteError(c, log, auth.ErrUnauthenticated.WithCause(err))
			return
		}
		c.Request = c.Request.WithContext(auth.WithPrincipal(c.Request.Context(), principal))
		if err := auth.Authorize(c.Request.Context(), policies...); err != nil {
			WriteError(c, log, err)
			return
		}
		c.Next()
	}
}

// RequirePolicy adds a stricter rule to a route inside an authenticated group.
func RequirePolicy(log *slog.Logger, policies ...auth.Policy) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := auth.Authorize(c.Request.Context(), policies...); err != nil {
			WriteError(c, log, err)
			return
		}
		c.Next()
	}
}

// Handler writes the result of fn as JSON, or the mapped error.
func Handler(log *slog.Logger, status int, fn func(c *gin.Context) (any, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		result, err := fn(c)
		if err != nil {
			WriteError(c, log, err)
			return
		}
		if status == http.StatusNoContent {
			c.Status(status)
			return
		}
		httpjson.WriteJSON(c.Writer, status, result)
	}
}
