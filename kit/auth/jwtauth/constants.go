package jwtauth

import "time"

// Algorithm is a JOSE signing algorithm. "none" does not exist here.
type Algorithm string

const (
	AlgorithmEdDSA Algorithm = "EdDSA"
	AlgorithmES256 Algorithm = "ES256"
	AlgorithmRS256 Algorithm = "RS256"
	AlgorithmHS256 Algorithm = "HS256"
)

const (
	// tokenType marks access tokens (RFC 9068) so refresh or ID tokens signed
	// with the same key are not accepted as access tokens.
	tokenType = "at+jwt"

	defaultTTL    = 15 * time.Minute
	defaultLeeway = 30 * time.Second

	minHMACKeyBytes = 32
	minRSAKeyBits   = 2048
)
