package lifecycle

import "context"

// Component is one long running part of a process: a server, a consumer, a relay.
type Component struct {
	Name string
	// Start blocks until the component stops. It must return when ctx is done
	// or after Stop is called.
	Start func(ctx context.Context) error
	// Stop is optional and drains in-flight work before ctx expires.
	Stop func(ctx context.Context) error
}
