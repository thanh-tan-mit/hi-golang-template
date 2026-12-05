package jwtauth

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

var testConfig = Config{Issuer: "https://issuer.test", Audience: "orders"}

func newPair(t *testing.T) (*Issuer, *Verifier, Key) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key := Key{ID: "k1", Algorithm: AlgorithmEdDSA, Signing: private, Verifying: public}
	issuer, err := NewIssuer(testConfig, key)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := NewVerifier(testConfig, key)
	if err != nil {
		t.Fatal(err)
	}
	return issuer, verifier, key
}

func TestIssueAndVerify(t *testing.T) {
	issuer, verifier, _ := newPair(t)

	token, err := issuer.IssueToken(Subject{ID: "u1", Roles: []string{"admin"}, Scopes: []string{"a", "b"}})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := verifier.VerifyToken(context.Background(), token)
	if err != nil {
		t.Fatal(err)
	}
	if principal.Subject != "u1" || !principal.HasRole("admin") || !principal.HasScope("b") || principal.Method != auth.MethodJWT {
		t.Fatalf("%+v", principal)
	}
}

func TestVerifyRejectsForgedAndMisusedTokens(t *testing.T) {
	_, verifier, key := newPair(t)
	_, otherPrivate, _ := ed25519.GenerateKey(rand.Reader)
	publicBytes := []byte(key.Verifying.(ed25519.PublicKey))

	valid := func() jwt.MapClaims {
		return jwt.MapClaims{
			"iss": testConfig.Issuer, "aud": testConfig.Audience, "sub": "u1",
			"exp": time.Now().Add(time.Minute).Unix(),
		}
	}
	sign := func(method jwt.SigningMethod, material any, typ, kid string, claims jwt.MapClaims) string {
		token := jwt.NewWithClaims(method, claims)
		token.Header["typ"], token.Header["kid"] = typ, kid
		raw, err := token.SignedString(material)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	with := func(name string, value any) jwt.MapClaims {
		claims := valid()
		if value == nil {
			delete(claims, name)
		} else {
			claims[name] = value
		}
		return claims
	}
	eddsa, signing := jwt.SigningMethodEdDSA, key.Signing

	if _, err := verifier.VerifyToken(context.Background(), sign(eddsa, signing, tokenType, "k1", valid())); err != nil {
		t.Fatalf("baseline token must be valid: %v", err)
	}
	cases := map[string]string{
		"alg none":         sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, tokenType, "k1", valid()),
		"alg confusion":    sign(jwt.SigningMethodHS256, publicBytes, tokenType, "k1", valid()),
		"wrong key":        sign(eddsa, otherPrivate, tokenType, "k1", valid()),
		"unknown kid":      sign(eddsa, signing, tokenType, "k2", valid()),
		"wrong typ":        sign(eddsa, signing, "JWT", "k1", valid()),
		"wrong issuer":     sign(eddsa, signing, tokenType, "k1", with("iss", "evil")),
		"wrong audience":   sign(eddsa, signing, tokenType, "k1", with("aud", "billing")),
		"missing audience": sign(eddsa, signing, tokenType, "k1", with("aud", nil)),
		"missing expiry":   sign(eddsa, signing, tokenType, "k1", with("exp", nil)),
		"expired":          sign(eddsa, signing, tokenType, "k1", with("exp", time.Now().Add(-time.Hour).Unix())),
		"issued in future": sign(eddsa, signing, tokenType, "k1", with("iat", time.Now().Add(time.Hour).Unix())),
		"missing subject":  sign(eddsa, signing, tokenType, "k1", with("sub", nil)),
		"not a token":      "abc",
	}
	for name, token := range cases {
		if _, err := verifier.VerifyToken(context.Background(), token); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestWeakKeysAreRejected(t *testing.T) {
	if _, err := NewIssuer(testConfig, Key{ID: "k", Algorithm: AlgorithmHS256, Signing: []byte("short")}); err == nil {
		t.Error("short HMAC key accepted")
	}
	if _, err := NewVerifier(testConfig, Key{ID: "k", Algorithm: AlgorithmRS256, Verifying: make([]byte, 64)}); err == nil {
		t.Error("mismatched key accepted")
	}
	if _, err := NewVerifier(Config{Issuer: "x"}); err == nil {
		t.Error("missing audience accepted")
	}
}
