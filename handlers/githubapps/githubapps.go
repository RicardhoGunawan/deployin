// Package githubapps connects GitHub through a GitHub App that GitHub creates from our manifest, so connecting is
// a few clicks on GitHub with nothing to copy.
package githubapps

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/netip"
	"net/url"
	"regexp"
	"strings"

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

const (
	stateKey  = "github_app_state"
	ReturnKey = "github_app_return"
	// ReturnPattern keeps the page to come back to on this site: a path, never //host or a full URL.
	ReturnPattern = `^/[A-Za-z0-9/_?=&.%-]*$`
)

type NewApp struct {
	Organization string `json:"organization"`
	Return       string `json:"return"`
}

func (f *NewApp) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Organization, rule.Max(39), rule.Regex(`^[A-Za-z0-9-]*$`)),
		rule.Field(&f.Return, rule.Max(255), rule.Regex(ReturnPattern), rule.NotRegex(`^//`)),
	)
}

// Create answers the form the browser posts to GitHub: where to post it and the manifest of the app to create.
func Create(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}
	params, err := r.Query[NewApp]()
	if err != nil {
		return web.Fail(err)
	}

	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return web.Fail(err)
	}
	state := hex.EncodeToString(random)
	r.Session().Put(stateKey, state)
	r.Session().Put(ReturnKey, params.Return)

	routes := map[string]string{"github-apps.store": "", "github-app-installations.store": "", "github-app-webhooks.store": ""}
	for name := range routes {
		if routes[name], err = urls.Route(r, name); err != nil {
			return web.Fail(err)
		}
	}
	home := urls.To(r, "/")
	manifest, err := json.Marshal(gitprovider.AppManifest(
		appName(m.Team.Name, state), home,
		routes["github-apps.store"], routes["github-app-installations.store"], routes["github-app-webhooks.store"],
		publicURL(home),
	))
	if err != nil {
		return web.Fail(err)
	}

	action := gitprovider.GitHubURL + "/settings/apps/new"
	if params.Organization != "" {
		action = gitprovider.GitHubURL + "/organizations/" + params.Organization + "/settings/apps/new"
	}

	return web.JSON(map[string]string{"action": action + "?state=" + state, "manifest": string(manifest)})
}

type Callback struct {
	Code  string `json:"code"`
	State string `json:"state"`
}

func (f *Callback) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code, rule.Max(100), rule.Regex(`^[A-Za-z0-9_-]*$`)),
		rule.Field(&f.State, rule.Max(100)),
	)
}

// Store is GitHub's redirect back after the app was created: the code is traded, once, for the app's credentials,
// and the user goes straight on to install the app and choose its repositories.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}
	params, err := r.Query[Callback]()
	if err != nil {
		return web.Fail(err)
	}
	expected, _ := r.Session().Pull[string](stateKey)
	if params.Code == "" || expected == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(params.State)) != 1 {
		return failed(r, "The GitHub connection expired or didn't start here. Try again.")
	}

	app, err := gitprovider.ConvertManifest(r, params.Code)
	if err != nil {
		return failed(r, "GitHub didn't create the app: "+err.Error())
	}
	provider := models.GitProvider{
		TeamID:        m.TeamID,
		Type:          models.GitProviderType(gitprovider.GitHub),
		Name:          "GitHub @" + app.Owner.Login,
		APIURL:        gitprovider.GitHubAPI,
		Username:      app.Owner.Login,
		Token:         crypt.NewEncrypted(""),
		AppID:         &app.ID,
		AppSlug:       &app.Slug,
		PrivateKey:    new(crypt.NewEncrypted(app.PEM)),
		WebhookSecret: new(crypt.NewEncrypted(app.WebhookSecret)),
	}
	if err := model.Create(r, &provider); err != nil {
		return web.Fail(err)
	}
	if err := actions.Audit(r, m.TeamID, "git_provider.created", actions.Subject{Type: "git_provider", ID: provider.ID.String()}, map[string]any{"type": "github_app", "app": app.Slug}); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(InstallURL(app.Slug))
}

func InstallURL(slug string) string {
	return gitprovider.GitHubURL + "/apps/" + url.PathEscape(slug) + "/installations/new"
}

// appName must be unique on all of GitHub and at most 34 characters.
func appName(team, state string) string {
	slug := strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(team), "-"), "-")
	if len(slug) > 20 {
		slug = strings.Trim(slug[:20], "-")
	}

	return strings.TrimPrefix(slug+"-paas-"+state[:6], "-")
}

// publicURL is false for a panel GitHub can't reach, where GitHub would refuse an active webhook.
func publicURL(home string) bool {
	u, err := url.Parse(home)
	if err != nil || u.Hostname() == "localhost" || strings.HasSuffix(u.Hostname(), ".test") || strings.HasSuffix(u.Hostname(), ".local") {
		return false
	}
	ip, err := netip.ParseAddr(u.Hostname())

	return err != nil || !(ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

func failed(r *web.Request, message string) *web.Response {
	inertia.Flash(r, "toast", message)

	return web.RedirectRoute("git-providers.index")
}
