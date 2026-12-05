package auth

import "slices"

// Principal is the verified caller. Identify a user with CallerID, which is
// derived from (Issuer, Subject). Subjects from different issuers may collide.
type Principal struct {
	Subject string
	Issuer  string
	Email   string
	Method  Method
	Roles   []string
	Scopes  []string
}

// HasRole reports whether the caller holds role.
func (p Principal) HasRole(role string) bool { return slices.Contains(p.Roles, role) }

// HasScope reports whether the caller was granted scope.
func (p Principal) HasScope(scope string) bool { return slices.Contains(p.Scopes, scope) }
