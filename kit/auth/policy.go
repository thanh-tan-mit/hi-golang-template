package auth

import "context"

// Policy decides whether an authenticated caller may proceed. Route policies
// are coarse. Ownership checks (is this record the caller's?) belong in the
// use case, otherwise any authenticated user can read any id.
type Policy func(principal Principal) bool

// RequireScopes allows callers holding every scope.
func RequireScopes(scopes ...string) Policy {
	return func(principal Principal) bool {
		for _, scope := range scopes {
			if !principal.HasScope(scope) {
				return false
			}
		}
		return len(scopes) > 0
	}
}

// RequireAnyRole allows callers holding at least one role.
func RequireAnyRole(roles ...string) Policy {
	return func(principal Principal) bool {
		for _, role := range roles {
			if principal.HasRole(role) {
				return true
			}
		}
		return false
	}
}

// Authorize checks every policy against the caller stored on ctx.
func Authorize(ctx context.Context, policies ...Policy) error {
	principal, ok := PrincipalFrom(ctx)
	if !ok {
		return ErrUnauthenticated
	}
	for _, policy := range policies {
		if !policy(principal) {
			return ErrForbidden
		}
	}
	return nil
}
