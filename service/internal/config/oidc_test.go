package config

import "testing"

func TestParseOIDCGrants(t *testing.T) {
	grants, err := ParseOIDCGrants("email=alice@example.com,scopes=orders:read|orders:write,roles=customer")
	if err != nil || len(grants) != 1 || grants[0].Email != "alice@example.com" || len(grants[0].Scopes) != 2 || grants[0].Roles[0] != "customer" {
		t.Fatalf("%+v %v", grants, err)
	}
	if _, err := ParseOIDCGrants("scopes=orders:read"); err == nil {
		t.Fatal("accepted a grant without an identity")
	}
}
