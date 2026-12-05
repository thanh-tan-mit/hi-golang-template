// Package jwtauth issues and verifies the service's own access tokens following
// RFC 8725. For tokens from Google, Firebase or an IdP use oidcauth.
package jwtauth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

type Issuer struct {
	cfg Config
	key Key
	now func() time.Time
}

// NewIssuer signs tokens with key.
func NewIssuer(cfg Config, key Key) (*Issuer, error) {
	if err := validateConfig(&cfg); err != nil {
		return nil, err
	}
	if key.ID == "" {
		return nil, errors.New("jwtauth: key id is required")
	}
	if err := validateKeyMaterial(key.Algorithm, key.Signing); err != nil {
		return nil, err
	}
	return &Issuer{cfg: cfg, key: key, now: time.Now}, nil
}

// IssueToken returns a short lived access token for subject.
func (i *Issuer) IssueToken(subject Subject) (string, error) {
	if subject.ID == "" {
		return "", errors.New("jwtauth: subject is required")
	}
	now := i.now()
	token := jwt.NewWithClaims(jwt.GetSigningMethod(string(i.key.Algorithm)), claimsDTO{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    i.cfg.Issuer,
			Subject:   subject.ID,
			Audience:  jwt.ClaimStrings{i.cfg.Audience},
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(i.cfg.TTL)),
			ID:        rand.Text(),
		},
		Email: subject.Email,
		Roles: subject.Roles,
		Scope: strings.Join(subject.Scopes, " "),
	})
	token.Header["typ"] = tokenType
	token.Header["kid"] = i.key.ID
	return token.SignedString(i.key.Signing)
}

type Verifier struct {
	keys   map[string]Key
	parser *jwt.Parser
	issuer string
}

// NewVerifier accepts tokens signed by any of keys, which allows rotation:
// publish the new key first, then start signing with it.
func NewVerifier(cfg Config, keys ...Key) (*Verifier, error) {
	if err := validateConfig(&cfg); err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, errors.New("jwtauth: at least one key is required")
	}
	byID := make(map[string]Key, len(keys))
	algorithms := make([]string, 0, len(keys))
	for _, key := range keys {
		if _, isDuplicate := byID[key.ID]; key.ID == "" || isDuplicate {
			return nil, errors.New("jwtauth: key ids must be unique and non empty")
		}
		if err := validateKeyMaterial(key.Algorithm, key.Verifying); err != nil {
			return nil, err
		}
		byID[key.ID] = key
		algorithms = append(algorithms, string(key.Algorithm))
	}
	parser := jwt.NewParser(
		jwt.WithValidMethods(algorithms),
		jwt.WithIssuer(cfg.Issuer),
		jwt.WithAudience(cfg.Audience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(cfg.Leeway),
	)
	return &Verifier{keys: byID, parser: parser, issuer: cfg.Issuer}, nil
}

// VerifyToken implements auth.TokenVerifier.
func (v *Verifier) VerifyToken(_ context.Context, raw string) (auth.Principal, error) {
	var claims claimsDTO
	if _, err := v.parser.ParseWithClaims(raw, &claims, v.findKey); err != nil {
		return auth.Principal{}, auth.ErrUnauthenticated.WithCause(err)
	}
	if claims.Subject == "" {
		return auth.Principal{}, auth.ErrUnauthenticated.WithCause(errors.New("empty subject"))
	}
	return auth.Principal{
		Subject: claims.Subject,
		Issuer:  v.issuer,
		Email:   claims.Email,
		Method:  auth.MethodJWT,
		Roles:   claims.Roles,
		Scopes:  strings.Fields(claims.Scope),
	}, nil
}

func (v *Verifier) findKey(token *jwt.Token) (any, error) {
	if typ, _ := token.Header["typ"].(string); typ != tokenType {
		return nil, fmt.Errorf("unexpected token type %q", typ)
	}
	id, _ := token.Header["kid"].(string)
	key, ok := v.keys[id]
	if !ok {
		return nil, errors.New("unknown key id")
	}
	if token.Method.Alg() != string(key.Algorithm) {
		return nil, errors.New("algorithm does not match key")
	}
	return key.Verifying, nil
}
