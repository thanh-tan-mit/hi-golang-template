package httpsec

import "time"

const (
	maxRequestIDLength = 64

	defaultBucketTTL = 10 * time.Minute
	defaultMaxKeys   = 100_000

	codeRateLimited = "rate_limited"
	codeCrossOrigin = "cross_origin_rejected"

	headerOrigin       = "Origin"
	headerForwardedFor = "X-Forwarded-For"
)

// Headers sent with every API response (OWASP REST Security Cheat Sheet).
var securityHeaders = map[string]string{
	"Cache-Control":             "no-store",
	"Content-Security-Policy":   "default-src 'none'; frame-ancestors 'none'",
	"Referrer-Policy":           "no-referrer",
	"Strict-Transport-Security": "max-age=31536000; includeSubDomains",
	"X-Content-Type-Options":    "nosniff",
	"X-Frame-Options":           "DENY",
}
