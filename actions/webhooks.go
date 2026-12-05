package actions

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
)

func NewWebhookSecret() (string, error) {
	return rand.Text(), nil
}

// VerifyWebhook accepts GitHub's and Gitea's HMAC-SHA256 body signatures, or GitLab's shared token.
func VerifyWebhook(header http.Header, body []byte, secret string) bool {
	if signature := header.Get("X-Hub-Signature-256"); signature != "" {
		return validHMAC(strings.TrimPrefix(signature, "sha256="), body, secret)
	}
	if signature := header.Get("X-Gitea-Signature"); signature != "" {
		return validHMAC(signature, body, secret)
	}
	if token := header.Get("X-Gitlab-Token"); token != "" {
		return subtle.ConstantTimeCompare([]byte(token), []byte(secret)) == 1
	}

	return false
}

func validHMAC(signature string, body []byte, secret string) bool {
	given, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)

	return hmac.Equal(given, mac.Sum(nil))
}
