// Package apikey authenticates machine clients with "<id>.<secret>" keys.
// Keys carry 256 random bits, so a fast SHA-256 is enough to store them;
// human passwords need package password instead.
package apikey

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

// ErrKeyNotFound is returned by a Store for an unknown id.
var ErrKeyNotFound = errors.New("api key not found")

// Store looks keys up by their public id.
type Store interface {
	FindByID(ctx context.Context, id string) (Record, error)
}

// GenerateKey returns the plaintext key, to be shown exactly once, and the
// record to persist.
func GenerateKey(owner string, scopes ...string) (string, Record) {
	id := hex.EncodeToString(readRandom(idBytes))
	secret := base64.RawURLEncoding.EncodeToString(readRandom(secretBytes))
	record := Record{ID: id, SecretHash: sha256.Sum256([]byte(secret)), Owner: owner, Scopes: scopes}
	return id + separator + secret, record
}

func readRandom(size int) []byte {
	buf := make([]byte, size)
	_, _ = rand.Read(buf) // documented to never fail
	return buf
}

// NewAuthenticator checks the X-API-Key header against store.
func NewAuthenticator(store Store) auth.Authenticator {
	return auth.AuthenticatorFunc(func(r *http.Request) (auth.Principal, error) {
		values := r.Header.Values(HeaderAPIKey)
		if len(values) == 0 {
			return auth.Principal{}, auth.ErrNoCredentials
		}
		id, secret, isValid := strings.Cut(values[0], separator)
		if len(values) > 1 || !isValid || id == "" || secret == "" {
			return auth.Principal{}, auth.ErrUnauthenticated.WithCause(errors.New("malformed api key"))
		}
		record, err := store.FindByID(r.Context(), id)
		if errors.Is(err, ErrKeyNotFound) {
			return auth.Principal{}, auth.ErrUnauthenticated.WithCause(err)
		}
		if err != nil {
			return auth.Principal{}, auth.ErrUnavailable.WithCause(err)
		}
		hash := sha256.Sum256([]byte(secret))
		if subtle.ConstantTimeCompare(hash[:], record.SecretHash[:]) != 1 {
			return auth.Principal{}, auth.ErrUnauthenticated.WithCause(errors.New("secret mismatch"))
		}
		if record.IsRevoked || (!record.ExpiresAt.IsZero() && !time.Now().Before(record.ExpiresAt)) {
			return auth.Principal{}, auth.ErrUnauthenticated.WithCause(errors.New("key revoked or expired"))
		}
		return auth.Principal{
			Subject: record.Owner,
			Issuer:  auth.IssuerAPIKey,
			Method:  auth.MethodAPIKey,
			Scopes:  record.Scopes,
		}, nil
	})
}
