// Command minttoken prints a demo access token. It is not an HTTP route.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth/jwtauth"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/config"
)

func main() {
	subject := flag.String("subject", "demo-user", "token subject")
	email := flag.String("email", "demo@example.com", "token email")
	roles := flag.String("roles", "customer", "comma separated roles")
	scopes := flag.String("scopes", "orders:read,orders:write", "comma separated scopes")
	flag.Parse()

	settings, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	issuer, err := jwtauth.NewIssuer(jwtauth.Config{
		Issuer:   settings.JWTIssuer,
		Audience: settings.JWTAudience,
	}, jwtauth.Key{
		ID:        settings.JWTKeyID,
		Algorithm: jwtauth.AlgorithmHS256,
		Signing:   []byte(settings.JWTHMACSecret),
	})
	if err != nil {
		log.Fatal(err)
	}
	token, err := issuer.IssueToken(jwtauth.Subject{
		ID:     *subject,
		Email:  *email,
		Roles:  split(*roles),
		Scopes: split(*scopes),
	})
	if err != nil {
		log.Fatal(err)
	}
	if _, err := fmt.Fprintln(os.Stdout, token); err != nil {
		log.Fatal(err)
	}
}

func split(value string) []string {
	if value == "" {
		return nil
	}
	return strings.Split(value, ",")
}
