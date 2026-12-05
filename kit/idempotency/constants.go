package idempotency

const (
	maxScopeLength = 191
	maxKeyLength   = 191
	hashBytes      = 32
	maxBodyBytes   = 64 << 10
)
