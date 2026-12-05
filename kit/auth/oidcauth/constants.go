package oidcauth

import "time"

const (
	// GoogleIssuer covers Google service account ID tokens (service to service).
	GoogleIssuer = "https://accounts.google.com"
	// FirebaseIssuerPrefix + project id is the issuer of Firebase ID tokens.
	FirebaseIssuerPrefix = "https://securetoken.google.com/"

	fetchTimeout = 5 * time.Second
)
