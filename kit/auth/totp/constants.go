package totp

const (
	periodSeconds = 30
	// allowedDrift is the number of periods accepted before and after now.
	allowedDrift = 1
	codeLength   = 6
)
