package httpclient

import "time"

// Config of an outbound client. The zero value is a safe default: 10s timeout,
// no retries and no redirects.
type Config struct {
	// Timeout covers the whole call including retries.
	Timeout    time.Duration
	MaxRetries int
	// MaxRedirects is 0 by default: custom auth headers would follow them.
	MaxRedirects int
	// IsPrivateNetworkBlocked protects against SSRF. Enable it whenever a user
	// can influence the destination URL.
	IsPrivateNetworkBlocked bool
}
