// Package mtls authenticates callers by client certificate. It only works when
// this process terminates TLS itself (VM, GKE, mesh passthrough). Behind a load
// balancer that terminates TLS, use oidcauth; never trust a certificate header.
package mtls

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

// NewServerConfig requires every client to present a certificate signed by the
// CA in clientCAFile.
func NewServerConfig(certFile, keyFile, clientCAFile string) (*tls.Config, error) {
	certificate, pool, err := loadPair(certFile, keyFile, clientCAFile)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{certificate},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    pool,
	}, nil
}

// NewClientConfig presents a client certificate and trusts only caFile.
func NewClientConfig(certFile, keyFile, caFile string) (*tls.Config, error) {
	certificate, pool, err := loadPair(certFile, keyFile, caFile)
	if err != nil {
		return nil, err
	}
	return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{certificate}, RootCAs: pool}, nil
}

func loadPair(certFile, keyFile, caFile string) (tls.Certificate, *x509.CertPool, error) {
	certificate, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("mtls: load key pair: %w", err)
	}
	pem, err := os.ReadFile(caFile)
	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("mtls: read ca: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return tls.Certificate{}, nil, errors.New("mtls: no certificate in ca file")
	}
	return certificate, pool, nil
}

// NewAuthenticator accepts verified certificates whose URI or DNS SAN is in
// allowed, for example "spiffe://prod/billing".
func NewAuthenticator(allowed ...string) auth.Authenticator {
	return auth.AuthenticatorFunc(func(r *http.Request) (auth.Principal, error) {
		if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 {
			return auth.Principal{}, auth.ErrNoCredentials
		}
		leaf := r.TLS.VerifiedChains[0][0]
		names := make([]string, 0, len(leaf.URIs)+len(leaf.DNSNames))
		for _, uri := range leaf.URIs {
			names = append(names, uri.String())
		}
		issuer := leaf.Issuer.String()
		for _, name := range append(names, leaf.DNSNames...) {
			if slices.Contains(allowed, name) {
				if issuer == "" || name == "" {
					return auth.Principal{}, auth.ErrUnauthenticated.WithCause(errors.New("certificate identity is empty"))
				}
				return auth.Principal{Subject: name, Issuer: issuer, Method: auth.MethodMTLS}, nil
			}
		}
		return auth.Principal{}, auth.ErrUnauthenticated.WithCause(errors.New("certificate identity not allowed"))
	})
}
