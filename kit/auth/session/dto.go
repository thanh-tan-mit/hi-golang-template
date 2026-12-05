package session

import (
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

// Config sets session lifetimes.
type Config struct {
	IdleTimeout     time.Duration
	AbsoluteTimeout time.Duration
}

// Session is the server side record. Only the hash of the cookie is stored, so
// a leaked table cannot be used to log in.
type Session struct {
	IDHash     string
	Principal  auth.Principal
	CreatedAt  time.Time
	LastSeenAt time.Time
}
