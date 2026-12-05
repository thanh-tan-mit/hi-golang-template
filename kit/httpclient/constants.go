package httpclient

import (
	"net/netip"
	"time"
)

const (
	HeaderIdempotencyKey = "Idempotency-Key"

	defaultTimeout         = 10 * time.Second
	defaultDialTimeout     = 3 * time.Second
	defaultIdleConnPerHost = 20

	baseBackoff   = 100 * time.Millisecond
	maxBackoff    = 2 * time.Second
	maxDrainBytes = 4 << 10
)

// Ranges that are routable in some networks but never a public destination.
var reservedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("2002::/16"),
}
