package config

import "testing"

func TestLoadRejectsShortSecret(t *testing.T) {
	_, err := LoadFrom(map[string]string{
		"MYSQL_DSN":        "root@tcp(127.0.0.1:3306)/app?parseTime=true",
		"JWT_ISSUER":       "https://orders.local",
		"JWT_AUDIENCE":     "orders-api",
		"JWT_HMAC_SECRET":  "too-short",
		"JWT_KEY_ID":       "local-1",
		"API_KEY_ID":       "keyid",
		"API_KEY_SECRET":   "0123456789abcdef0123456789abcdef", // gitleaks:allow
		"API_KEY_OWNER":    "partner",
		"API_KEY_SCOPES":   "orders:read",
		"WEBHOOK_KEY_ID":   "partner",
		"WEBHOOK_SECRET":   "0123456789abcdef0123456789abcdef", // gitleaks:allow
		"WEBHOOK_AUDIENCE": "orders-api",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadAcceptsExplicitSecrets(t *testing.T) {
	settings, err := LoadFrom(validEnv())
	if err != nil {
		t.Fatal(err)
	}
	if settings.RateProviderOrder[0] != "erapi" || settings.JWTHMACSecret == "" {
		t.Fatalf("%+v", settings.RateProviderOrder)
	}
}

func validEnv() map[string]string {
	return map[string]string{
		"MYSQL_DSN":        "root@tcp(127.0.0.1:3306)/app?parseTime=true",
		"JWT_ISSUER":       "https://orders.local",
		"JWT_AUDIENCE":     "orders-api",
		"JWT_HMAC_SECRET":  "0123456789abcdef0123456789abcdef", // gitleaks:allow
		"JWT_KEY_ID":       "local-1",
		"API_KEY_ID":       "keyid",
		"API_KEY_SECRET":   "abcdef0123456789abcdef0123456789", // gitleaks:allow
		"API_KEY_OWNER":    "partner",
		"API_KEY_SCOPES":   "orders:read,orders:write",
		"WEBHOOK_KEY_ID":   "partner",
		"WEBHOOK_SECRET":   "fedcba9876543210fedcba9876543210", // gitleaks:allow
		"WEBHOOK_AUDIENCE": "orders-api",
	}
}
