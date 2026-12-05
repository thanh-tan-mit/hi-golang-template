// Package password hashes human passwords with Argon2id and offers HTTP Basic
// authentication. Basic is for internal tools; rate limit every login route.
package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"golang.org/x/crypto/argon2"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

// ErrUserNotFound is returned by a CredentialStore for an unknown user.
var ErrUserNotFound = errors.New("user not found")

var errMalformedHash = errors.New("password: malformed hash")

// slots bounds concurrent hashing because every call holds memoryKiB of RAM.
var slots = make(chan struct{}, maxConcurrent)

type params struct {
	memory, iterations uint32
	parallelism        uint8
}

// HashPassword returns a self describing PHC string.
func HashPassword(password string) (string, error) {
	if password == "" || len(password) > maxPasswordBytes {
		return "", errors.New("password: empty or too long")
	}
	salt := make([]byte, saltBytes)
	_, _ = rand.Read(salt) // documented to never fail
	current := params{memory: memoryKiB, iterations: iterations, parallelism: parallelism}
	key := deriveKey(password, salt, current, keyBytes)
	return fmt.Sprintf(hashFormat, argon2.Version, memoryKiB, iterations, parallelism,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword compares in constant time. shouldRehash is true when the hash
// uses weaker settings than today's and should be replaced after login.
func VerifyPassword(password, encoded string) (isMatch, shouldRehash bool, err error) {
	if len(password) > maxPasswordBytes {
		return false, false, nil
	}
	stored, salt, key, err := parseHash(encoded)
	if err != nil {
		return false, false, err
	}
	candidate := deriveKey(password, salt, stored, uint32(len(key)))
	isMatch = subtle.ConstantTimeCompare(candidate, key) == 1
	shouldRehash = isMatch && (stored.memory < memoryKiB || stored.iterations < iterations)
	return isMatch, shouldRehash, nil
}

func deriveKey(password string, salt []byte, p params, size uint32) []byte {
	slots <- struct{}{}
	defer func() { <-slots }()
	return argon2.IDKey([]byte(password), salt, p.iterations, p.memory, p.parallelism, size)
}

func parseHash(encoded string) (params, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return params{}, nil, nil, errMalformedHash
	}
	var version int
	var p params
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return params{}, nil, nil, errMalformedHash
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.iterations, &p.parallelism); err != nil {
		return params{}, nil, nil, errMalformedHash
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[4])
	key, keyErr := base64.RawStdEncoding.DecodeString(parts[5])
	isOutOfRange := p.memory > maxMemoryKiB || p.iterations < 1 || p.iterations > maxIterations ||
		p.parallelism < 1 || p.parallelism > maxParallelism ||
		len(salt) < minSaltBytes || len(salt) > maxSaltBytes || len(key) < minHashBytes || len(key) > maxHashBytes
	if saltErr != nil || keyErr != nil || isOutOfRange {
		return params{}, nil, nil, errMalformedHash
	}
	return p, salt, key, nil
}

// CredentialStore returns the stored hash and the principal of a user.
type CredentialStore interface {
	FindCredential(ctx context.Context, username string) (string, auth.Principal, error)
}

// NewBasicAuthenticator authenticates HTTP Basic credentials.
func NewBasicAuthenticator(store CredentialStore) (auth.Authenticator, error) {
	// Unknown users are checked against this hash so they take as long as
	// known ones and cannot be enumerated by timing.
	decoy, err := HashPassword(rand.Text())
	if err != nil {
		return nil, err
	}
	return auth.AuthenticatorFunc(func(r *http.Request) (auth.Principal, error) {
		username, given, hasCredentials := r.BasicAuth()
		if !hasCredentials {
			return auth.Principal{}, auth.ErrNoCredentials
		}
		encoded, principal, err := store.FindCredential(r.Context(), username)
		isUnknown := errors.Is(err, ErrUserNotFound)
		if err != nil && !isUnknown {
			return auth.Principal{}, auth.ErrUnavailable.WithCause(err)
		}
		if isUnknown {
			encoded = decoy
		}
		isMatch, _, err := VerifyPassword(given, encoded)
		if err != nil {
			return auth.Principal{}, auth.ErrUnavailable.WithCause(err)
		}
		if isUnknown || !isMatch {
			return auth.Principal{}, auth.ErrUnauthenticated
		}
		if principal.Issuer == "" {
			principal.Issuer = auth.IssuerBasic
		}
		principal.Method = auth.MethodBasic
		if _, err := principal.CallerID(); err != nil {
			return auth.Principal{}, auth.ErrUnauthenticated.WithCause(err)
		}
		return principal, nil
	}), nil
}
