package httpsec

import (
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
	"github.com/thanh-tan-mit/hi-golang-template/kit/httpjson"
)

type bucket struct {
	limiter *rate.Limiter
	seenAt  time.Time
}

// RateLimiter is per process: with N instances the effective limit is N times
// higher. Use Redis or the load balancer for a global limit.
type RateLimiter struct {
	cfg     RateLimitConfig
	mu      sync.Mutex
	buckets map[string]*bucket
}

// NewRateLimiter creates a keyed token bucket limiter.
func NewRateLimiter(cfg RateLimitConfig) *RateLimiter {
	if cfg.MaxKeys <= 0 {
		cfg.MaxKeys = defaultMaxKeys
	}
	if cfg.TTL <= 0 {
		cfg.TTL = defaultBucketTTL
	}
	return &RateLimiter{cfg: cfg, buckets: make(map[string]*bucket)}
}

// IsAllowed consumes one token of key.
func (l *RateLimiter) IsAllowed(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	entry, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= l.cfg.MaxKeys {
			l.evictIdle(now)
		}
		if len(l.buckets) >= l.cfg.MaxKeys {
			return false
		}
		entry = &bucket{limiter: rate.NewLimiter(rate.Limit(l.cfg.PerSecond), l.cfg.Burst)}
		l.buckets[key] = entry
	}
	entry.seenAt = now
	return entry.limiter.AllowN(now, 1)
}

func (l *RateLimiter) evictIdle(now time.Time) {
	for key, entry := range l.buckets {
		if now.Sub(entry.seenAt) > l.cfg.TTL {
			delete(l.buckets, key)
		}
	}
}

// LimitRate rejects callers over their budget with 429. Paths listed in
// RateLimitConfig.SkipPaths are forwarded without taking a token.
func LimitRate(log *slog.Logger, limiter *RateLimiter, getKey func(*http.Request) string) Middleware {
	limited := apperr.NewError(apperr.KindRateLimited, codeRateLimited, "too many requests")
	skip := make(map[string]struct{}, len(limiter.cfg.SkipPaths))
	for _, path := range limiter.cfg.SkipPaths {
		skip[path] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := skip[r.URL.Path]; ok {
				next.ServeHTTP(w, r)
				return
			}
			if !limiter.IsAllowed(getKey(r)) {
				w.Header().Set("Retry-After", "1")
				httpjson.WriteError(w, r, log, limited)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// NewClientIPResolver returns the caller address. X-Forwarded-For is attacker
// controlled, so it is read only when the peer is a trusted proxy, from the
// right, skipping trusted hops.
func NewClientIPResolver(trustedProxies ...netip.Prefix) func(*http.Request) string {
	isTrusted := func(value string) bool {
		address, err := netip.ParseAddr(value)
		if err != nil {
			return false
		}
		for _, prefix := range trustedProxies {
			if prefix.Contains(address.Unmap()) {
				return true
			}
		}
		return false
	}
	return func(r *http.Request) string {
		peer, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			peer = r.RemoteAddr
		}
		if !isTrusted(peer) {
			return peer
		}
		hops := strings.Split(strings.Join(r.Header.Values(headerForwardedFor), ","), ",")
		for i := len(hops) - 1; i >= 0; i-- {
			hop := strings.TrimSpace(hops[i])
			if _, err := netip.ParseAddr(hop); err != nil {
				return peer
			}
			if !isTrusted(hop) {
				return hop
			}
		}
		return peer
	}
}
