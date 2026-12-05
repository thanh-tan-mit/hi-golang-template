package httpjson

const (
	HeaderRequestID = "X-Request-Id"

	contentTypeJSON    = "application/json"
	contentTypeProblem = "application/problem+json"

	codeBodyTooLarge     = "body_too_large"
	codeInvalidBody      = "invalid_body"
	codeUnsupportedMedia = "unsupported_media_type"
)
