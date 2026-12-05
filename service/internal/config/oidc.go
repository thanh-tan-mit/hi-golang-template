package config

import (
	"strings"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth/oidcauth"
)

// ParseOIDCGrants reads grants separated by ';'. One grant is
// email=alice@example.com,scopes=orders:read|orders:write,roles=customer
// or the same form with subject= instead of email=.
func ParseOIDCGrants(raw string) ([]oidcauth.Identity, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var identities []oidcauth.Identity
	for _, part := range strings.Split(raw, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		identity := oidcauth.Identity{}
		for _, field := range strings.Split(part, ",") {
			key, value, ok := strings.Cut(strings.TrimSpace(field), "=")
			if !ok || value == "" {
				return nil, errGrant(part)
			}
			switch key {
			case "email":
				identity.Email = value
			case "subject":
				identity.Subject = value
			case "scopes":
				identity.Scopes = splitGrantList(value)
			case "roles":
				identity.Roles = splitGrantList(value)
			default:
				return nil, errGrant(part)
			}
		}
		if identity.Email == "" && identity.Subject == "" {
			return nil, errGrant(part)
		}
		if len(identity.Scopes) == 0 {
			return nil, errGrant(part)
		}
		identities = append(identities, identity)
	}
	return identities, nil
}

func splitGrantList(value string) []string {
	parts := strings.Split(value, "|")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func errGrant(part string) error {
	return &grantError{part: part}
}

type grantError struct{ part string }

func (e *grantError) Error() string { return "OIDC_GRANTS entry is invalid: " + e.part }
