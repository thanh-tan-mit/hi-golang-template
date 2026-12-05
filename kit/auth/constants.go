package auth

// Method names the credential type that authenticated a request.
type Method string

const (
	MethodJWT       Method = "jwt"
	MethodOIDC      Method = "oidc"
	MethodAPIKey    Method = "api_key"
	MethodSignature Method = "signature"
	MethodSession   Method = "session"
	MethodBasic     Method = "basic"
	MethodMTLS      Method = "mtls"
)

const (
	HeaderAuthorization = "Authorization"
	schemeBearer        = "bearer"

	codeUnauthenticated = "unauthenticated"
	codeForbidden       = "forbidden"
	codeAuthUnavailable = "authentication_unavailable"

	maxTokenBytes = 8 << 10
)
