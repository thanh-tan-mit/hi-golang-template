package apperr

// Kind classifies a failure so transports can map it without knowing the domain.
type Kind uint8

const (
	KindInternal Kind = iota
	KindInvalid
	KindUnauthenticated
	KindForbidden
	KindNotFound
	KindConflict
	KindPrecondition
	KindRateLimited
	KindUnavailable
	KindTimeout
)

const (
	CodeInternal    = "internal_error"
	messageInternal = "internal error"
)
