package gitprovider

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"strconv"
	"time"
)

// GitHubAPI is GitHub's API; tests point it and GitHubURL at a fake server.
var GitHubAPI = "https://api.github.com"

// AppManifest describes the GitHub App GitHub creates for us when the user confirms it, so nobody copies an ID or
// a secret by hand. The app is private: only the account that creates it can install it.
func AppManifest(name, home, callback, setup, webhook string, webhookActive bool) map[string]any {
	return map[string]any{
		"name":            name,
		"url":             home,
		"redirect_url":    callback,
		"setup_url":       setup,
		"setup_on_update": true,
		"public":          false,
		"hook_attributes": map[string]any{"url": webhook, "active": webhookActive},
		"default_events":  []string{"push", "pull_request"},
		"default_permissions": map[string]string{
			"contents":      "read",
			"metadata":      "read",
			"pull_requests": "read",
		},
	}
}

// AppCredentials is what GitHub hands back, once, for a code from the manifest flow.
type AppCredentials struct {
	ID            int64  `json:"id"`
	Slug          string `json:"slug"`
	PEM           string `json:"pem"`
	WebhookSecret string `json:"webhook_secret"`
	Owner         struct {
		Login string `json:"login"`
	} `json:"owner"`
}

func ConvertManifest(ctx context.Context, code string) (AppCredentials, error) {
	var app AppCredentials
	err := Client{Type: GitHub, APIURL: GitHubAPI}.do(ctx, http.MethodPost, "/app-manifests/"+code+"/conversions", nil, &app)
	if err == nil && (app.ID == 0 || app.PEM == "") {
		err = errors.New("GitHub didn't return the app's credentials")
	}

	return app, err
}

type App struct {
	ID         int64
	PrivateKey string
}

// jwt is the app's own short-lived credential, signed with its private key, used only to mint installation tokens.
func (a App) jwt() (string, error) {
	block, _ := pem.Decode([]byte(a.PrivateKey))
	if block == nil {
		return "", errors.New("the GitHub App's private key is unreadable")
	}
	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return "", err
	}
	now := time.Now()
	encode := func(v any) string {
		raw, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(raw)
	}
	// iat is backdated a minute because GitHub rejects tokens issued "in the future" by a slightly fast clock.
	unsigned := encode(map[string]string{"alg": "RS256", "typ": "JWT"}) + "." +
		encode(map[string]any{"iat": now.Add(-time.Minute).Unix(), "exp": now.Add(9 * time.Minute).Unix(), "iss": strconv.FormatInt(a.ID, 10)})
	digest := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}

	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

func (a App) client() (Client, error) {
	token, err := a.jwt()
	return Client{Type: GitHub, APIURL: GitHubAPI, Token: token}, err
}

// Installation answers the account an installation of this app belongs to, and fails for any other app's.
func (a App) Installation(ctx context.Context, id int64) (string, error) {
	client, err := a.client()
	if err != nil {
		return "", err
	}
	var installation struct {
		Account struct {
			Login string `json:"login"`
		} `json:"account"`
	}
	err = client.do(ctx, http.MethodGet, "/app/installations/"+strconv.FormatInt(id, 10), nil, &installation)

	return installation.Account.Login, err
}

// InstallationToken mints a token that reads the repositories the installation was granted, valid for an hour.
func (a App) InstallationToken(ctx context.Context, id int64) (string, time.Time, error) {
	client, err := a.client()
	if err != nil {
		return "", time.Time{}, err
	}
	var token struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	err = client.do(ctx, http.MethodPost, "/app/installations/"+strconv.FormatInt(id, 10)+"/access_tokens", nil, &token)

	return token.Token, token.ExpiresAt, err
}
