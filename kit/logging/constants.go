package logging

// Format selects the JSON field naming of the output.
type Format string

const (
	FormatJSON Format = "json"
	FormatGCP  Format = "gcp"
)

const (
	redactedValue = "[REDACTED]"

	keyService = "service"
	keyTraceID = "trace_id"
	keySpanID  = "span_id"

	keyGCPTrace    = "logging.googleapis.com/trace"
	keyGCPSpan     = "logging.googleapis.com/spanId"
	keyGCPSeverity = "severity"
	keyGCPMessage  = "message"
)

// Attribute keys whose values are never written, compared case insensitively.
var sensitiveKeys = []string{
	"password", "secret", "token", "access_token", "refresh_token",
	"authorization", "cookie", "api_key", "otp", "pin", "private_key",
}
