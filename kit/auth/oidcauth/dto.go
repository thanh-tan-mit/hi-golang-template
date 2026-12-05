package oidcauth

// Identity is an allow-listed caller. Scopes and roles are assigned by this
// service. They are never read from the token.
type Identity struct {
	Subject string
	Email   string
	Scopes  []string
	Roles   []string
}

// Config describes one trusted identity provider.
type Config struct {
	Issuer   string
	Audience string
	// AllowedEmails and AllowedSubjects restrict who may call. Use them for
	// service to service: anyone can mint a Google ID token for your audience,
	// so the audience alone does not identify a trusted caller.
	AllowedEmails   []string
	AllowedSubjects []string
	// Identities maps an allow-listed subject or email to scopes and roles.
	// A matching identity wins over AllowedEmails. Token claims are not used.
	Identities []Identity
	// IsAnyIdentityAllowed accepts every user of the issuer. Only for end user
	// login providers such as your own Firebase project. Scopes still come
	// only from Identities.
	IsAnyIdentityAllowed bool
}

type claimsDTO struct {
	Email           string `json:"email"`
	IsEmailVerified bool   `json:"email_verified"`
}
