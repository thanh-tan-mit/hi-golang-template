package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

// IssuerRouter picks a verifier by the token's issuer, so a service can accept
// its own JWTs, Google ID tokens and Firebase tokens on the same header.
type IssuerRouter map[string]TokenVerifier

// VerifyToken reads the unverified "iss" claim only to choose a verifier. The
// chosen verifier must check the signature and the issuer itself.
func (r IssuerRouter) VerifyToken(ctx context.Context, token string) (Principal, error) {
	issuer, err := peekIssuer(token)
	if err != nil {
		return Principal{}, ErrUnauthenticated.WithCause(err)
	}
	verifier, ok := r[issuer]
	if !ok {
		return Principal{}, ErrUnauthenticated.WithCause(errors.New("unknown issuer"))
	}
	return verifier.VerifyToken(ctx, token)
}

func peekIssuer(token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", errors.New("not a compact JWS")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", err
	}
	var claims struct {
		Issuer string `json:"iss"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return "", err
	}
	return claims.Issuer, nil
}
