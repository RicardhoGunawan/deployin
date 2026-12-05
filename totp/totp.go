// Package totp implements RFC 6238 time-based one-time passwords (SHA-1, 6 digits, 30 seconds), as authenticator apps expect.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const period = 30

var encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret returns a random 160-bit secret, base32-encoded.
func NewSecret() string {
	key := make([]byte, 20)
	_, _ = rand.Read(key)

	return encoding.EncodeToString(key)
}

// Code returns the code for the secret at t.
func Code(secret string, t time.Time) (string, error) {
	key, err := encoding.DecodeString(strings.ToUpper(strings.ReplaceAll(secret, " ", "")))
	if err != nil {
		return "", err
	}

	return code(key, uint64(t.Unix()/period)), nil
}

func code(key []byte, counter uint64) string {
	mac := hmac.New(sha1.New, key)
	_ = binary.Write(mac, binary.BigEndian, counter)
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff

	return fmt.Sprintf("%06d", value%1_000_000)
}

// Verify accepts the code for t or one step either side, to allow for clock drift.
func Verify(secret, input string, t time.Time) bool {
	key, err := encoding.DecodeString(strings.ToUpper(secret))
	input = strings.ReplaceAll(input, " ", "")
	if err != nil || len(input) != 6 {
		return false
	}

	counter := uint64(t.Unix() / period)
	ok := false
	for _, c := range []uint64{counter - 1, counter, counter + 1} {
		if subtle.ConstantTimeCompare([]byte(code(key, c)), []byte(input)) == 1 {
			ok = true
		}
	}

	return ok
}

// URI is the otpauth:// link authenticator apps read from a QR code or a paste.
func URI(issuer, account, secret string) string {
	label := url.PathEscape(issuer + ":" + account)
	q := url.Values{"secret": {secret}, "issuer": {issuer}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}

	return "otpauth://totp/" + label + "?" + q.Encode()
}
