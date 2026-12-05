package bootstrap

import (
	"context"
	"crypto/sha256"
	"net/http"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
	"github.com/thanh-tan-mit/hi-golang-template/kit/auth/apikey"
	"github.com/thanh-tan-mit/hi-golang-template/kit/auth/jwtauth"
	"github.com/thanh-tan-mit/hi-golang-template/kit/auth/oidcauth"
	"github.com/thanh-tan-mit/hi-golang-template/kit/auth/signature"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/config"
)

type authenticators struct {
	callers auth.Authenticator
	webhook auth.Authenticator
}

func buildAuth(settings config.Settings) (authenticators, error) {
	secret := []byte(settings.JWTHMACSecret)
	key := jwtauth.Key{
		ID:        settings.JWTKeyID,
		Algorithm: jwtauth.AlgorithmHS256,
		Signing:   secret,
		Verifying: append([]byte(nil), secret...),
	}
	jwtCfg := jwtauth.Config{Issuer: settings.JWTIssuer, Audience: settings.JWTAudience}
	verifier, err := jwtauth.NewVerifier(jwtCfg, key)
	if err != nil {
		return authenticators{}, err
	}
	router := auth.IssuerRouter{settings.JWTIssuer: verifier}
	if settings.OIDCIssuer != "" {
		identities, err := config.ParseOIDCGrants(settings.OIDCGrants)
		if err != nil {
			return authenticators{}, err
		}
		// The verifier refreshes keys for the life of the process, so this
		// context must not be a request context.
		oidcVerifier, err := oidcauth.NewVerifier(context.Background(), oidcauth.Config{
			Issuer:     settings.OIDCIssuer,
			Audience:   settings.OIDCAudience,
			Identities: identities,
		})
		if err != nil {
			return authenticators{}, err
		}
		router[settings.OIDCIssuer] = oidcVerifier
	}
	record := apikey.Record{
		ID:         settings.APIKeyID,
		SecretHash: sha256.Sum256([]byte(settings.APIKeySecret)),
		Owner:      settings.APIKeyOwner,
		Scopes:     settings.APIKeyScopes,
	}
	apiAuth := roleAPIKey(apikey.NewAuthenticator(apiKeyStore{record: record}), settings.APIKeyRoles)
	callers := auth.NewChain(apiAuth, auth.NewBearerAuthenticator(router))
	webhook, err := signature.NewAuthenticator(signature.Config{Audience: settings.WebhookAudience}, secretStore{
		id:     settings.WebhookKeyID,
		secret: []byte(settings.WebhookSecret),
	}, signature.NewMemoryNonceStore(webhookNonceCapacity))
	if err != nil {
		return authenticators{}, err
	}
	return authenticators{callers: callers, webhook: webhook}, nil
}

func roleAPIKey(next auth.Authenticator, roles []string) auth.Authenticator {
	return auth.AuthenticatorFunc(func(r *http.Request) (auth.Principal, error) {
		principal, err := next.Authenticate(r)
		if err != nil {
			return auth.Principal{}, err
		}
		principal.Roles = append([]string(nil), roles...)
		return principal, nil
	})
}

type apiKeyStore struct {
	record apikey.Record
}

func (s apiKeyStore) FindByID(_ context.Context, id string) (apikey.Record, error) {
	if id != s.record.ID {
		return apikey.Record{}, apikey.ErrKeyNotFound
	}
	return s.record, nil
}

type secretStore struct {
	id     string
	secret []byte
}

func (s secretStore) FindSecret(_ context.Context, id string) ([]byte, error) {
	if id != s.id {
		return nil, signature.ErrSecretNotFound
	}
	return s.secret, nil
}
