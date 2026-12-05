package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

// Issuer namespaces keep two credential types from sharing a subject string.
// JWT and OIDC use the token issuer. The other authenticators set one of these.
const (
	IssuerAPIKey    = "apikey"
	IssuerBasic     = "basic"
	IssuerSignature = "signature"
	IssuerSession   = "session"
)

// errEmptyIdentity is returned by CallerID when the issuer or the subject is
// missing. Callers fail closed: they do not fall back to the subject alone.
var errEmptyIdentity = errors.New("auth: issuer and subject are required")

// CallerID is the hex SHA-256 of issuer and subject. It is 64 characters, safe
// to store, and different for the same subject issued by different credentials.
func (p Principal) CallerID() (string, error) {
	if strings.TrimSpace(p.Issuer) == "" || strings.TrimSpace(p.Subject) == "" {
		return "", errEmptyIdentity
	}
	sum := sha256.Sum256([]byte(p.Issuer + "\x00" + p.Subject))
	return hex.EncodeToString(sum[:]), nil
}
