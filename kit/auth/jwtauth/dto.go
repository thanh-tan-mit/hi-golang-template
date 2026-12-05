package jwtauth

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Config binds tokens to one issuer and one audience.
type Config struct {
	Issuer   string
	Audience string
	TTL      time.Duration
	Leeway   time.Duration
}

// Key is bound to exactly one algorithm. Signing is nil on verify-only keys.
// Material: []byte for HS256, ed25519 / ecdsa / rsa keys otherwise.
type Key struct {
	ID        string
	Algorithm Algorithm
	Signing   any
	Verifying any
}

// Subject is what a new token asserts.
type Subject struct {
	ID     string
	Email  string
	Roles  []string
	Scopes []string
}

type claimsDTO struct {
	jwt.RegisteredClaims
	Email string   `json:"email,omitempty"`
	Roles []string `json:"roles,omitempty"`
	Scope string   `json:"scope,omitempty"`
}
