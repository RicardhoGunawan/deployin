package gitprovider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// GitHubURL is where GitHub's OAuth pages live; GitHub Enterprise would use its own host.
var GitHubURL = "https://github.com"

// OAuthApp is an OAuth application the platform owner registered with GitHub or GitLab.
type OAuthApp struct {
	Type         string
	BaseURL      string
	ClientID     string
	ClientSecret string
}

type Token struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Error        string `json:"error"`
}

// APIURL is the API the app's tokens are used against.
func (a OAuthApp) APIURL() string {
	if a.Type == GitLab {
		return a.BaseURL
	}
	if a.BaseURL == "https://github.com" {
		return "https://api.github.com"
	}

	return a.BaseURL + "/api/v3"
}

// AuthorizeURL is where the user approves the app; GitHub returns a token that can read repositories and add
// webhooks, GitLab one for its API.
func (a OAuthApp) AuthorizeURL(redirect, state string) string {
	query := url.Values{"client_id": {a.ClientID}, "redirect_uri": {redirect}, "state": {state}}
	if a.Type == GitLab {
		query.Set("response_type", "code")
		query.Set("scope", "api read_repository")
		return a.BaseURL + "/oauth/authorize?" + query.Encode()
	}
	query.Set("scope", "repo admin:repo_hook read:user")

	return a.BaseURL + "/login/oauth/authorize?" + query.Encode()
}

func (a OAuthApp) Exchange(ctx context.Context, code, redirect string) (Token, error) {
	return a.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirect}})
}

func (a OAuthApp) Refresh(ctx context.Context, refreshToken, redirect string) (Token, error) {
	return a.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}, "redirect_uri": {redirect}})
}

func (a OAuthApp) token(ctx context.Context, form url.Values) (Token, error) {
	base, err := url.Parse(a.BaseURL)
	if err != nil || base.Scheme != "https" || base.Host == "" {
		return Token{}, errors.New("the OAuth URL must be https")
	}
	form.Set("client_id", a.ClientID)
	form.Set("client_secret", a.ClientSecret)
	endpoint := a.BaseURL + "/oauth/token"
	if a.Type == GitHub {
		endpoint = a.BaseURL + "/login/oauth/access_token"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	res, err := HTTP.Do(req)
	if err != nil {
		return Token{}, fmt.Errorf("reaching %s: %w", base.Host, err)
	}
	defer res.Body.Close()

	var token Token
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&token); err != nil {
		return Token{}, fmt.Errorf("%s answered %s", base.Host, res.Status)
	}
	if res.StatusCode != http.StatusOK || token.Error != "" || token.AccessToken == "" {
		return Token{}, ErrUnauthorized
	}

	return token, nil
}
