package password

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

func TestHashAndVerify(t *testing.T) {
	first, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	second, _ := HashPassword("correct horse")
	if first == second || strings.Contains(first, "correct") {
		t.Fatal("hashes must be salted and opaque")
	}
	isMatch, shouldRehash, err := VerifyPassword("correct horse", first)
	if err != nil || !isMatch || shouldRehash {
		t.Fatal(isMatch, shouldRehash, err)
	}
	if isMatch, _, _ := VerifyPassword("wrong", first); isMatch {
		t.Fatal("wrong password accepted")
	}
}

func TestOversizedParametersAreRejected(t *testing.T) {
	for _, encoded := range []string{
		"$argon2id$v=19$m=4000000000,t=2,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=19456,t=0,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$",
		"plaintext",
	} {
		if isMatch, _, err := VerifyPassword("x", encoded); isMatch || err == nil {
			t.Errorf("%s accepted", encoded)
		}
	}
}

type users map[string]string

func (u users) FindCredential(_ context.Context, name string) (string, auth.Principal, error) {
	hash, ok := u[name]
	if !ok {
		return "", auth.Principal{}, ErrUserNotFound
	}
	return hash, auth.Principal{Subject: name}, nil
}

func TestBasicAuthenticator(t *testing.T) {
	hash, _ := HashPassword("pw")
	authenticator, err := NewBasicAuthenticator(users{"an": hash})
	if err != nil {
		t.Fatal(err)
	}
	attempt := func(user, pw string) error {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.SetBasicAuth(user, pw)
		_, err := authenticator.Authenticate(request)
		return err
	}
	if err := attempt("an", "pw"); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{"an", "no"}, {"nobody", "pw"}} {
		if err := attempt(c[0], c[1]); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("%v: %v", c, err)
		}
	}
}
