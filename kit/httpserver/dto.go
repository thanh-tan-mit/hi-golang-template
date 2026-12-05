package httpserver

import "context"

// Check reports whether one dependency is usable.
type Check func(ctx context.Context) error
