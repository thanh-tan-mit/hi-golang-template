package signature

import "time"

// Config of a verifier. Audience is a fixed name of this service agreed with
// the caller; it stops a signed request being replayed against another service.
type Config struct {
	Audience  string
	MaxSkew   time.Duration
	BodyLimit int64
}

// Credential signs outgoing requests.
type Credential struct {
	KeyID    string
	Secret   []byte
	Audience string
}
