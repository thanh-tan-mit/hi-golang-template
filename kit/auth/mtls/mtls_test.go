package mtls

import (
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

func requestWith(state *tls.ConnectionState) *http.Request {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.TLS = state
	return request
}

func TestOnlyVerifiedAllowedIdentitiesPass(t *testing.T) {
	spiffe, _ := url.Parse("spiffe://prod/billing")
	leaf := &x509.Certificate{URIs: []*url.URL{spiffe}, Issuer: pkix.Name{CommonName: "prod-ca"}}
	verified := &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{leaf}}}
	authenticator := NewAuthenticator("spiffe://prod/billing")

	principal, err := authenticator.Authenticate(requestWith(verified))
	if err != nil || principal.Subject != "spiffe://prod/billing" {
		t.Fatalf("%+v %v", principal, err)
	}
	if _, err := NewAuthenticator("spiffe://prod/other").Authenticate(requestWith(verified)); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Errorf("unlisted identity: %v", err)
	}
	unverified := &tls.ConnectionState{PeerCertificates: []*x509.Certificate{leaf}}
	for _, state := range []*tls.ConnectionState{nil, unverified} {
		if _, err := authenticator.Authenticate(requestWith(state)); !errors.Is(err, auth.ErrNoCredentials) {
			t.Errorf("unverified certificate: %v", err)
		}
	}
}
