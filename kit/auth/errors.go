package auth

import (
	"errors"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
)

var (
	// ErrNoCredentials means the request carries nothing this authenticator
	// understands, so a chain may try the next one.
	ErrNoCredentials = errors.New("no credentials")

	// ErrUnauthenticated is deliberately vague: the client never learns why.
	ErrUnauthenticated = apperr.NewError(apperr.KindUnauthenticated, codeUnauthenticated, "authentication failed")
	ErrForbidden       = apperr.NewError(apperr.KindForbidden, codeForbidden, "permission denied")
	// ErrUnavailable is returned when credentials could not be checked.
	ErrUnavailable = apperr.NewError(apperr.KindUnavailable, codeAuthUnavailable, "authentication unavailable")
)
