// Package oidcauth verifies ID tokens from OpenID Connect providers: Google
// service accounts, Firebase Auth, Keycloak, Auth0, Entra ID and others. Keys
// are discovered and rotated automatically.
package oidcauth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

type Verifier struct {
	cfg      Config
	verifier *oidc.IDTokenVerifier
}

// NewVerifier discovers the provider. ctx must outlive the verifier because it
// is also used to refresh signing keys; never pass a request context.
func NewVerifier(ctx context.Context, cfg Config) (*Verifier, error) {
	if cfg.Issuer == "" || cfg.Audience == "" {
		return nil, errors.New("oidcauth: issuer and audience are required")
	}
	hasAllowList := len(cfg.AllowedEmails) > 0 || len(cfg.AllowedSubjects) > 0 || len(cfg.Identities) > 0
	if !hasAllowList && !cfg.IsAnyIdentityAllowed {
		return nil, errors.New("oidcauth: set an allow list or IsAnyIdentityAllowed")
	}
	ctx = oidc.ClientContext(ctx, &http.Client{Timeout: fetchTimeout})
	provider, err := oidc.NewProvider(ctx, cfg.Issuer)
	if err != nil {
		return nil, fmt.Errorf("oidcauth: discover %s: %w", cfg.Issuer, err)
	}
	verifier := provider.VerifierContext(ctx, &oidc.Config{
		ClientID:             cfg.Audience,
		SupportedSigningAlgs: []string{oidc.RS256, oidc.ES256},
	})
	return &Verifier{cfg: cfg, verifier: verifier}, nil
}

// VerifyToken implements auth.TokenVerifier.
func (v *Verifier) VerifyToken(ctx context.Context, raw string) (auth.Principal, error) {
	token, err := v.verifier.Verify(ctx, raw)
	if err != nil {
		return auth.Principal{}, auth.ErrUnauthenticated.WithCause(err)
	}
	var claims claimsDTO
	if err := token.Claims(&claims); err != nil {
		return auth.Principal{}, auth.ErrUnauthenticated.WithCause(err)
	}
	grant, granted := v.grant(token.Subject, claims)
	if token.Subject == "" || !v.isAllowed(token.Subject, claims, granted) {
		return auth.Principal{}, auth.ErrUnauthenticated.WithCause(errors.New("identity not allowed"))
	}
	principal := auth.Principal{
		Subject: token.Subject,
		Issuer:  token.Issuer,
		Method:  auth.MethodOIDC,
		Scopes:  append([]string(nil), grant.Scopes...),
		Roles:   append([]string(nil), grant.Roles...),
	}
	if claims.IsEmailVerified {
		principal.Email = claims.Email
	}
	return principal, nil
}

func (v *Verifier) grant(subject string, claims claimsDTO) (Identity, bool) {
	for _, identity := range v.cfg.Identities {
		if identity.Subject != "" && identity.Subject == subject {
			return identity, true
		}
		if identity.Email != "" && claims.IsEmailVerified && identity.Email == claims.Email {
			return identity, true
		}
	}
	return Identity{}, false
}

func (v *Verifier) isAllowed(subject string, claims claimsDTO, granted bool) bool {
	if granted {
		return true
	}
	if v.cfg.IsAnyIdentityAllowed {
		return true
	}
	if slices.Contains(v.cfg.AllowedSubjects, subject) {
		return true
	}
	return claims.IsEmailVerified && slices.Contains(v.cfg.AllowedEmails, claims.Email)
}
