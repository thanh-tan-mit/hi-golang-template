package jwtauth

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"errors"
	"fmt"
)

func validateConfig(cfg *Config) error {
	if cfg.Issuer == "" || cfg.Audience == "" {
		return errors.New("jwtauth: issuer and audience are required")
	}
	if cfg.TTL <= 0 {
		cfg.TTL = defaultTTL
	}
	if cfg.Leeway <= 0 {
		cfg.Leeway = defaultLeeway
	}
	return nil
}

// validateKeyMaterial rejects weak keys and algorithm / key type mismatches.
func validateKeyMaterial(algorithm Algorithm, material any) error {
	isValid := false
	switch key := material.(type) {
	case []byte:
		isValid = algorithm == AlgorithmHS256 && len(key) >= minHMACKeyBytes
	case ed25519.PrivateKey:
		isValid = algorithm == AlgorithmEdDSA && len(key) == ed25519.PrivateKeySize
	case ed25519.PublicKey:
		isValid = algorithm == AlgorithmEdDSA && len(key) == ed25519.PublicKeySize
	case *ecdsa.PrivateKey:
		isValid = algorithm == AlgorithmES256 && key.Curve == elliptic.P256()
	case *ecdsa.PublicKey:
		isValid = algorithm == AlgorithmES256 && key.Curve == elliptic.P256()
	case *rsa.PrivateKey:
		isValid = algorithm == AlgorithmRS256 && key.N.BitLen() >= minRSAKeyBits
	case *rsa.PublicKey:
		isValid = algorithm == AlgorithmRS256 && key.N.BitLen() >= minRSAKeyBits
	}
	if !isValid {
		return fmt.Errorf("jwtauth: weak or mismatched key for %q", algorithm)
	}
	return nil
}
