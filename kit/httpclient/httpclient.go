// Package httpclient builds outbound clients with timeouts, opt-in retries and
// an SSRF guard.
package httpclient

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
)

// ErrBlockedAddress is returned when the SSRF guard refuses a destination.
var ErrBlockedAddress = errors.New("httpclient: destination address is not public")

// New returns a configured client. Always pass a context with the request.
func New(cfg Config) *http.Client {
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	dialer := &net.Dialer{Timeout: defaultDialTimeout}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = defaultIdleConnPerHost
	if cfg.IsPrivateNetworkBlocked {
		// Checked after DNS resolution, so rebinding cannot bypass it. A proxy
		// would dial on our behalf, so it is disabled.
		dialer.Control = refusePrivateAddress
		transport.Proxy = nil
	}
	transport.DialContext = dialer.DialContext

	return &http.Client{
		Timeout:   cfg.Timeout,
		Transport: &retryTransport{next: transport, maxRetries: cfg.MaxRetries},
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) > cfg.MaxRedirects {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
}

func refusePrivateAddress(_, address string, _ syscall.RawConn) error {
	addressPort, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBlockedAddress, err)
	}
	if !isPublicAddress(addressPort.Addr()) {
		return ErrBlockedAddress
	}
	return nil
}

func isPublicAddress(address netip.Addr) bool {
	address = address.Unmap()
	if !address.IsGlobalUnicast() || address.IsPrivate() {
		return false
	}
	for _, prefix := range reservedPrefixes {
		if prefix.Contains(address) {
			return false
		}
	}
	return true
}

// TokenSource returns the credential for an outbound call, for example a Google
// ID token of the target audience. It should cache until shortly before expiry.
type TokenSource func(ctx context.Context) (string, error)

// WithBearerToken adds "Authorization: Bearer" to every request of client.
// Use a dedicated client per destination so the token never leaks elsewhere.
func WithBearerToken(client *http.Client, host string, source TokenSource) *http.Client {
	clone := *client
	next := clone.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	clone.Transport = &bearerTransport{next: next, host: host, source: source}
	return &clone
}

type bearerTransport struct {
	next   http.RoundTripper
	host   string
	source TokenSource
}

func (t *bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != t.host || r.URL.Scheme != "https" {
		return nil, fmt.Errorf("httpclient: refusing to send token to %s://%s", r.URL.Scheme, r.URL.Host)
	}
	token, err := t.source(r.Context())
	if err != nil {
		return nil, fmt.Errorf("httpclient: get token: %w", err)
	}
	clone := r.Clone(r.Context())
	clone.Header.Set("Authorization", "Bearer "+token)
	return t.next.RoundTrip(clone)
}
