// Package signature authenticates requests signed with HMAC-SHA256, the usual
// scheme for webhooks and partner APIs. The signature covers the key id,
// audience, method, path, query, timestamp, nonce and body.
//
// The path is signed as the server receives it, so a proxy that rewrites paths
// will break verification.
package signature

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

// ErrSecretNotFound is returned by a SecretStore for an unknown key id.
var ErrSecretNotFound = errors.New("signing secret not found")

var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// SecretStore returns the shared secret of a key id.
type SecretStore interface {
	FindSecret(ctx context.Context, keyID string) ([]byte, error)
}

type verifier struct {
	cfg     Config
	secrets SecretStore
	nonces  NonceStore
	now     func() time.Time
}

// NewAuthenticator verifies signed requests. The principal subject is the key id.
func NewAuthenticator(cfg Config, secrets SecretStore, nonces NonceStore) (auth.Authenticator, error) {
	if cfg.Audience == "" || secrets == nil || nonces == nil {
		return nil, errors.New("signature: audience, secret store and nonce store are required")
	}
	if cfg.MaxSkew <= 0 {
		cfg.MaxSkew = defaultMaxSkew
	}
	if cfg.BodyLimit <= 0 {
		cfg.BodyLimit = defaultBodyLimit
	}
	return &verifier{cfg: cfg, secrets: secrets, nonces: nonces, now: time.Now}, nil
}

// Authenticate implements auth.Authenticator. The body stays readable.
func (v *verifier) Authenticate(r *http.Request) (auth.Principal, error) {
	given := r.Header.Get(HeaderSignature)
	if given == "" {
		return auth.Principal{}, auth.ErrNoCredentials
	}
	keyID, timestamp, nonce := r.Header.Get(HeaderKeyID), r.Header.Get(HeaderTimestamp), r.Header.Get(HeaderNonce)
	if !isToken(keyID, 1, maxKeyIDLength) || !isToken(nonce, minNonceLength, maxNonceLength) {
		return reject("malformed key id or nonce")
	}
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return reject("malformed timestamp")
	}
	if age := v.now().Sub(time.Unix(seconds, 0)); age > v.cfg.MaxSkew || age < -v.cfg.MaxSkew {
		return reject("timestamp outside allowed window")
	}

	secret, err := v.secrets.FindSecret(r.Context(), keyID)
	if errors.Is(err, ErrSecretNotFound) {
		return reject("unknown key id")
	}
	if err != nil {
		return auth.Principal{}, auth.ErrUnavailable.WithCause(err)
	}
	if len(secret) < minSecretBytes {
		return auth.Principal{}, auth.ErrUnavailable.WithCause(errors.New("signing secret is too short"))
	}

	body, err := readBody(r, v.cfg.BodyLimit)
	if err != nil {
		return auth.Principal{}, auth.ErrUnauthenticated.WithCause(err)
	}
	expected := computeSignature(secret, keyID, v.cfg.Audience, r, timestamp, nonce, body)
	decoded, err := hex.DecodeString(given)
	if err != nil || !hmac.Equal(decoded, expected) {
		return reject("signature mismatch")
	}

	// Saved only after the signature is proven, so strangers cannot fill the store.
	isNew, err := v.nonces.SaveNonce(r.Context(), keyID+":"+nonce, 2*v.cfg.MaxSkew)
	if err != nil {
		return auth.Principal{}, auth.ErrUnavailable.WithCause(err)
	}
	if !isNew {
		return reject("replayed request")
	}
	return auth.Principal{
		Subject: keyID,
		Issuer:  auth.IssuerSignature + ":" + v.cfg.Audience,
		Method:  auth.MethodSignature,
	}, nil
}

// SignRequest adds the signature headers to an outgoing request.
func SignRequest(r *http.Request, credential Credential) error {
	if len(credential.Secret) < minSecretBytes {
		return errors.New("signature: secret is too short")
	}
	body, err := readBody(r, defaultBodyLimit)
	if err != nil {
		return err
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := rand.Text()
	sum := computeSignature(credential.Secret, credential.KeyID, credential.Audience, r, timestamp, nonce, body)
	r.Header.Set(HeaderKeyID, credential.KeyID)
	r.Header.Set(HeaderTimestamp, timestamp)
	r.Header.Set(HeaderNonce, nonce)
	r.Header.Set(HeaderSignature, hex.EncodeToString(sum))
	return nil
}

func computeSignature(secret []byte, keyID, audience string, r *http.Request, timestamp, nonce string, body []byte) []byte {
	bodyHash := sha256.Sum256(body)
	path := r.URL.EscapedPath()
	if path == "" {
		path = "/"
	}
	canonical := strings.Join([]string{
		canonicalVersion, keyID, audience, r.Method, path, r.URL.RawQuery,
		timestamp, nonce, hex.EncodeToString(bodyHash[:]),
	}, "\n")
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(canonical))
	return mac.Sum(nil)
}

func readBody(r *http.Request, limit int64) ([]byte, error) {
	if r.Body == nil {
		return nil, nil
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, errors.New("signature: body too large")
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return body, nil
}

func isToken(value string, minLength, maxLength int) bool {
	return len(value) >= minLength && len(value) <= maxLength && tokenPattern.MatchString(value)
}

func reject(reason string) (auth.Principal, error) {
	return auth.Principal{}, auth.ErrUnauthenticated.WithCause(errors.New(reason))
}
