// Package auth defines how callers are authenticated and authorized,
// independent of any web framework. Every path fails closed.
package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// Authenticator turns request credentials into a Principal.
type Authenticator interface {
	Authenticate(r *http.Request) (Principal, error)
}

// AuthenticatorFunc adapts a function to Authenticator.
type AuthenticatorFunc func(r *http.Request) (Principal, error)

func (f AuthenticatorFunc) Authenticate(r *http.Request) (Principal, error) { return f(r) }

// TokenVerifier verifies a bearer token. It is shared by HTTP and gRPC.
type TokenVerifier interface {
	VerifyToken(ctx context.Context, token string) (Principal, error)
}

// NewChain tries each authenticator in order. Only ErrNoCredentials moves on to
// the next one: a request with a bad credential is rejected immediately.
func NewChain(authenticators ...Authenticator) Authenticator {
	return AuthenticatorFunc(func(r *http.Request) (Principal, error) {
		for _, authenticator := range authenticators {
			principal, err := authenticator.Authenticate(r)
			if errors.Is(err, ErrNoCredentials) {
				continue
			}
			if err != nil {
				return Principal{}, err
			}
			if _, err := principal.CallerID(); err != nil {
				return Principal{}, ErrUnauthenticated.WithCause(err)
			}
			return principal, nil
		}
		return Principal{}, ErrUnauthenticated.WithCause(ErrNoCredentials)
	})
}

// NewBearerAuthenticator reads "Authorization: Bearer <token>".
func NewBearerAuthenticator(verifier TokenVerifier) Authenticator {
	return AuthenticatorFunc(func(r *http.Request) (Principal, error) {
		token, err := ParseBearerHeader(r.Header.Values(HeaderAuthorization))
		if err != nil {
			return Principal{}, err
		}
		return verifier.VerifyToken(r.Context(), token)
	})
}

// ParseBearerHeader extracts the token from the Authorization header values.
func ParseBearerHeader(values []string) (string, error) {
	if len(values) == 0 {
		return "", ErrNoCredentials
	}
	if len(values) > 1 {
		return "", ErrUnauthenticated.WithCause(errors.New("multiple authorization headers"))
	}
	scheme, token, hasToken := strings.Cut(values[0], " ")
	if !strings.EqualFold(scheme, schemeBearer) {
		return "", ErrNoCredentials
	}
	if !hasToken || token == "" || len(token) > maxTokenBytes || strings.ContainsAny(token, " \t") {
		return "", ErrUnauthenticated.WithCause(errors.New("malformed bearer token"))
	}
	return token, nil
}

type principalKey struct{}

// WithPrincipal stores the verified caller on the context.
func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, principal)
}

// PrincipalFrom returns the verified caller, if any.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalKey{}).(Principal)
	return principal, ok
}
