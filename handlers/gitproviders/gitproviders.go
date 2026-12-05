package gitproviders

import (
	"errors"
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

type NewProvider struct {
	Type   string `json:"type"`
	Name   string `json:"name"`
	Token  string `json:"token"`
	APIURL string `json:"api_url"`
}

func (f *NewProvider) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Type, rule.Required, rule.In(gitprovider.GitHub, gitprovider.GitLab)),
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Token, rule.Required, rule.Max(500)),
		rule.Field(&f.APIURL, rule.Max(255), rule.URLSchemes("https")),
	)
}

func Index(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	providers, err := models.TeamGitProviders(m.TeamID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{"providers": providers, "canManage": m.CanManage(), "oauth": map[string]bool{}, "apps": nil}
	for _, kind := range []string{gitprovider.GitHub, gitprovider.GitLab} {
		_, ok, err := actions.OAuthApp(r, kind)
		if err != nil {
			return web.Fail(err)
		}
		props["oauth"].(map[string]bool)[kind] = ok
	}

	// The platform owner registers the OAuth apps, so only they see the settings and the callback URLs to register.
	platform, err := auth.Can(r, models.ManagePlatform(m))
	if err != nil {
		return web.Fail(err)
	}
	if platform {
		apps := map[string]any{}
		for prop, key := range map[string]string{"github_client_id": models.SettingGitHubClientID, "gitlab_url": models.SettingGitLabURL, "gitlab_client_id": models.SettingGitLabClientID} {
			if apps[prop], err = models.Setting(r, key); err != nil {
				return web.Fail(err)
			}
		}
		for prop, kind := range map[string]string{"github_callback": gitprovider.GitHub, "gitlab_callback": gitprovider.GitLab} {
			if apps[prop], err = urls.Route(r, "git-oauth.callback", "type", kind); err != nil {
				return web.Fail(err)
			}
		}
		props["apps"] = apps
	}

	return inertia.Render("GitProviders/Index", props)
}

// Store connects a provider after checking the token against its API, so a typo fails here rather than mid-deploy.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[NewProvider]()
	if err != nil {
		return web.Fail(err)
	}
	apiURL := strings.TrimRight(form.APIURL, "/")
	if apiURL == "" {
		apiURL = gitprovider.DefaultAPIURL(form.Type)
	}

	client := gitprovider.Client{Type: form.Type, APIURL: apiURL, Token: form.Token}
	username, err := client.User(r)
	switch {
	case errors.Is(err, gitprovider.ErrUnauthorized):
		return web.Invalid("token", "The provider rejected this token.")
	case errors.Is(err, gitprovider.ErrBlockedHost):
		return web.Invalid("api_url", "That address is on a private network.")
	case err != nil:
		return web.Invalid("api_url", "Couldn't reach the provider: "+err.Error())
	}

	provider := models.GitProvider{
		TeamID:   m.TeamID,
		Type:     models.GitProviderType(form.Type),
		Name:     form.Name,
		APIURL:   apiURL,
		Username: username,
		Token:    crypt.NewEncrypted(form.Token),
	}
	if err := model.Create(r, &provider); err != nil {
		return web.Fail(err)
	}
	if err := actions.Audit(r, m.TeamID, "git_provider.created", subject(&provider), map[string]any{"type": form.Type, "username": username}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Connected as "+username+".")

	return web.RedirectRoute("git-providers.index")
}

func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}

	provider, err := models.TeamGitProviders(m.TeamID).FromRoute(r, "git_provider")
	if err != nil {
		return web.Fail(err)
	}
	inUse, err := model.Query[models.Service]().WhereEq("git_provider_id", provider.ID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if inUse {
		return web.Invalid("provider", "Services still build from this provider. Switch them first.")
	}

	if err := model.Delete(r, &provider); err != nil {
		return web.Fail(err)
	}
	if err := actions.Audit(r, m.TeamID, "git_provider.deleted", subject(&provider), nil); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("git-providers.index")
}

func subject(p *models.GitProvider) actions.Subject {
	return actions.Subject{Type: "git_provider", ID: p.ID.String()}
}
