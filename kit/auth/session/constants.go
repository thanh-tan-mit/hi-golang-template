package session

import "time"

const (
	// The __Host- prefix makes browsers require Secure, Path=/ and no Domain.
	cookieName = "__Host-session"

	tokenBytes = 32

	defaultIdleTimeout     = 30 * time.Minute
	defaultAbsoluteTimeout = 8 * time.Hour
)
