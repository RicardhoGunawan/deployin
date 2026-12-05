package totp

import (
	"encoding/base32"
	"testing"
	"time"
)

// RFC 6238 appendix B, SHA-1, truncated to 6 digits.
func TestCodesMatchTheRFCVectors(t *testing.T) {
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	for unix, want := range map[int64]string{
		59:          "287082",
		1111111109:  "081804",
		1111111111:  "050471",
		1234567890:  "005924",
		2000000000:  "279037",
		20000000000: "353130",
	} {
		got, err := Code(secret, time.Unix(unix, 0))
		if err != nil || got != want {
			t.Errorf("Code at %d = %s (%v), want %s", unix, got, err, want)
		}
	}
}

func TestVerifyAllowsOneStepOfDrift(t *testing.T) {
	secret := NewSecret()
	now := time.Unix(1_800_000_000, 0)
	previous, _ := Code(secret, now.Add(-30*time.Second))
	stale, _ := Code(secret, now.Add(-90*time.Second))

	if !Verify(secret, previous, now) {
		t.Error("expected the previous step's code to pass")
	}
	if Verify(secret, stale, now) && stale != previous {
		t.Error("expected a code three steps old to fail")
	}
	if Verify(secret, "12345", now) || Verify(secret, "abcdef", now) {
		t.Error("expected malformed codes to fail")
	}
}
