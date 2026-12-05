package httpsec

import "time"

// CORSConfig lists exact origins, such as "https://app.example.com".
type CORSConfig struct {
	AllowedOrigins []string
	AllowedMethods []string
	AllowedHeaders []string
	// IsCredentialsAllowed lets browsers send cookies.
	IsCredentialsAllowed bool
	MaxAge               time.Duration
}

// RateLimitConfig sets a token bucket per key.
type RateLimitConfig struct {
	PerSecond float64
	Burst     int
	// MaxKeys bounds memory. New keys are refused once it is reached.
	MaxKeys int
	TTL     time.Duration
	// SkipPaths are not counted. Use them for load-balancer probes.
	SkipPaths []string
}
