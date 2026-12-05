// Package totp adds a second factor with RFC 6238 one time codes. A six digit
// code is guessable: always rate limit verification per account. Store secrets
// encrypted at rest.
package totp

import (
	"context"
	"crypto/subtle"
	"fmt"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// UsedStepStore remembers accepted time steps so a code works only once.
type UsedStepStore interface {
	MarkUsed(ctx context.Context, accountID string, step int64) (isNew bool, err error)
}

// Enrollment is shown to the user once, usually as a QR code of URL.
type Enrollment struct {
	Secret string
	URL    string
}

// GenerateEnrollment creates a secret for an authenticator app.
func GenerateEnrollment(issuer, account string) (Enrollment, error) {
	key, err := totp.Generate(totp.GenerateOpts{Issuer: issuer, AccountName: account})
	if err != nil {
		return Enrollment{}, fmt.Errorf("totp: generate: %w", err)
	}
	return Enrollment{Secret: key.Secret(), URL: key.URL()}, nil
}

// VerifyCode reports whether code is valid now and has not been used before.
func VerifyCode(ctx context.Context, store UsedStepStore, accountID, secret, code string, now time.Time) (bool, error) {
	if len(code) != codeLength {
		return false, nil
	}
	current := now.Unix() / periodSeconds
	for step := current - allowedDrift; step <= current+allowedDrift; step++ {
		expected, err := totp.GenerateCodeCustom(secret, time.Unix(step*periodSeconds, 0), totp.ValidateOpts{
			Period: periodSeconds, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
		})
		if err != nil {
			return false, fmt.Errorf("totp: compute code: %w", err)
		}
		if subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return store.MarkUsed(ctx, accountID, step)
		}
	}
	return false, nil
}
