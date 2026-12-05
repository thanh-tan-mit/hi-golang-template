package apikey

const (
	// HeaderAPIKey is the only accepted location. Keys in query strings end up
	// in access logs and browser history.
	HeaderAPIKey = "X-API-Key"

	idBytes     = 8
	secretBytes = 32
	separator   = "."
)
