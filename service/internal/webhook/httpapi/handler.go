// Package httpapi accepts HMAC-signed webhook calls.
package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
	"github.com/thanh-tan-mit/hi-golang-template/kit/ginx"
	"github.com/thanh-tan-mit/hi-golang-template/kit/httpjson"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/webhook"
)

// Handler verifies the body with the signature middleware, then acknowledges it.
type Handler struct {
	Log *slog.Logger
}

// ServeAccept handles POST /v1/webhooks/events.
func (h Handler) ServeAccept() gin.HandlerFunc {
	return ginx.Handler(h.Log, http.StatusAccepted, h.accept)
}

func (h Handler) accept(c *gin.Context) (any, error) {
	principal, ok := auth.PrincipalFrom(c.Request.Context())
	if !ok || principal.Method != auth.MethodSignature {
		return nil, auth.ErrUnauthenticated
	}
	var request webhook.EventRequest
	if err := httpjson.DecodeJSON(c.Writer, c.Request, webhook.MaxBodyBytes, &request); err != nil {
		return nil, err
	}
	if request.Event == "" {
		return nil, apperr.NewError(apperr.KindInvalid, webhook.CodeInvalidEvent, "event is required")
	}
	return webhook.EventResponse{Status: "accepted", KeyID: principal.Subject}, nil
}
