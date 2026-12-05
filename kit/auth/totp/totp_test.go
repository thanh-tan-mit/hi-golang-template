package totp

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

type used map[string]bool

func (u used) MarkUsed(_ context.Context, account string, step int64) (bool, error) {
	key := account + strconv.FormatInt(step, 10)
	if u[key] {
		return false, nil
	}
	u[key] = true
	return true, nil
}

func TestCodeWorksOnceWithinItsWindow(t *testing.T) {
	enrollment, err := GenerateEnrollment("demo", "an@example.com")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	code, err := totp.GenerateCode(enrollment.Secret, now)
	if err != nil {
		t.Fatal(err)
	}
	store := used{}
	verify := func(code string, at time.Time) bool {
		isValid, err := VerifyCode(context.Background(), store, "a1", enrollment.Secret, code, at)
		if err != nil {
			t.Fatal(err)
		}
		return isValid
	}

	if verify(code, now.Add(5*time.Minute)) {
		t.Error("stale code accepted")
	}
	if !verify(code, now.Add(20*time.Second)) {
		t.Error("code within drift rejected")
	}
	if verify(code, now) {
		t.Error("code accepted twice")
	}
	if verify("12345", now) {
		t.Error("short code accepted")
	}
}
