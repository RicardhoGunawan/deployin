// Package gitoauth connects a git provider through the platform's OAuth app instead of a pasted token.
package gitoauth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/gitprovider"
	"app/models"
)

const sessionKey = "git_oauth_state"

// Create sends the user to the provider to approve the platform's OAuth app.
func Create(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}
	kind := r.PathValue("type")
	if !validKind(kind) {
		return web.Abort(http.StatusNotFound)
	}
	app, ok, err := oauthApp(r, kind)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return failed(r, "Sign-in with this provider isn't set up yet.")
	}

	state := make([]byte, 24)
	if _, err := rand.Read(state); err != nil {
		return web.Fail(err)
	}
	r.Session().Put(sessionKey, kind+":"+hex.EncodeToString(state))
	redirect, err := urls.Route(r, "git-oauth.callback", "type", kind)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Location(app.AuthorizeURL(redirect, hex.EncodeToString(state)))
}

type Callback struct {
	Code  string `json:"code"`
	State string `json:"state"`
	Error string `json:"error"`
}

func (f *Callback) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code, rule.Max(500)),
		rule.Field(&f.State, rule.Max(100)),
		rule.Field(&f.Error, rule.Max(100)),
	)
}

// Store is the provider's redirect back: it checks the state the session holds, so another site can't attach its
// own account to this team, then trades the code for a token and saves the connection.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}
	kind := r.PathValue("type")
	if !validKind(kind) {
		return web.Abort(http.StatusNotFound)
	}
	params, err := r.Query[Callback]()
	if err != nil {
		return web.Fail(err)
	}

	expected, _ := r.Session().Pull[string](sessionKey)
	given := kind + ":" + params.State
	if params.State == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(given)) != 1 {
		return failed(r, "The sign-in expired or didn't start here. Try again.")
	}
	if params.Error != "" || params.Code == "" {
		return failed(r, "The provider didn't approve the connection.")
	}

	app, ok, err := oauthApp(r, kind)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return failed(r, "Sign-in with this provider isn't set up yet.")
	}
	redirect, err := urls.Route(r, "git-oauth.callback", "type", kind)
	if err != nil {
		return web.Fail(err)
	}
	token, err := app.Exchange(r, params.Code, redirect)
	if err != nil {
		return failed(r, "The provider refused the sign-in: "+err.Error())
	}
	username, err := gitprovider.Client{Type: kind, APIURL: app.APIURL(), Token: token.AccessToken}.User(r)
	if err != nil {
		return failed(r, "Couldn't read the connected account: "+err.Error())
	}

	provider := models.GitProvider{
		TeamID:   m.TeamID,
		Type:     models.GitProviderType(kind),
		Name:     map[string]string{gitprovider.GitHub: "GitHub", gitprovider.GitLab: "GitLab"}[kind] + " @" + username,
		APIURL:   app.APIURL(),
		Username: username,
		Token:    crypt.NewEncrypted(token.AccessToken),
	}
	if token.RefreshToken != "" && token.ExpiresIn > 0 {
		expires := time.Now().Add(time.Duration(token.ExpiresIn) * time.Second)
		provider.RefreshToken, provider.TokenExpiresAt = new(crypt.NewEncrypted(token.RefreshToken)), &expires
	}
	if err := model.Create(r, &provider); err != nil {
		return web.Fail(err)
	}
	if err := actions.Audit(r, m.TeamID, "git_provider.created", actions.Subject{Type: "git_provider", ID: provider.ID.String()}, map[string]any{"type": kind, "username": username, "via": "oauth"}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Connected as "+username+".")

	return web.RedirectRoute("git-providers.index")
}

func oauthApp(r *web.Request, kind string) (gitprovider.OAuthApp, bool, error) {
	return actions.OAuthApp(r, kind)
}

func validKind(kind string) bool {
	return kind == gitprovider.GitHub || kind == gitprovider.GitLab
}

func failed(r *web.Request, message string) *web.Response {
	inertia.Flash(r, "toast", message)

	return web.RedirectRoute("git-providers.index")
}
