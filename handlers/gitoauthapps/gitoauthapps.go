// Package gitoauthapps stores the OAuth apps the platform owner registered with GitHub and GitLab.
package gitoauthapps

import (
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// OAuthApps leaves a secret alone when its field is empty, since the page never receives the current one.
type OAuthApps struct {
	GitHubClientID     string `json:"github_client_id"`
	GitHubClientSecret string `json:"github_client_secret"`
	GitLabURL          string `json:"gitlab_url"`
	GitLabClientID     string `json:"gitlab_client_id"`
	GitLabClientSecret string `json:"gitlab_client_secret"`
}

func (f *OAuthApps) Rules() validation.Rules {
	id := rule.Regex(`^[A-Za-z0-9._-]*$`)
	return validation.For(f,
		rule.Field(&f.GitHubClientID, rule.Max(100), id),
		rule.Field(&f.GitHubClientSecret, rule.Max(200), id),
		rule.Field(&f.GitLabURL, rule.Max(255), rule.URLSchemes("https")),
		rule.Field(&f.GitLabClientID, rule.Max(100), id),
		rule.Field(&f.GitLabClientSecret, rule.Max(200), id),
	)
}

func Update(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManagePlatform(m)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[OAuthApps]()
	if err != nil {
		return web.Fail(err)
	}

	plain := map[string]string{
		models.SettingGitHubClientID: form.GitHubClientID,
		models.SettingGitLabClientID: form.GitLabClientID,
		models.SettingGitLabURL:      strings.TrimRight(form.GitLabURL, "/"),
	}
	for key, value := range plain {
		if err := models.SetSetting(r, key, value); err != nil {
			return web.Fail(err)
		}
	}
	for key, value := range map[string]string{models.SettingGitHubClientSecret: form.GitHubClientSecret, models.SettingGitLabClientSecret: form.GitLabClientSecret} {
		if value == "" {
			continue
		}
		if err := models.SetSecretSetting(r, key, value); err != nil {
			return web.Fail(err)
		}
	}
	if err := actions.Audit(r, m.TeamID, "platform.git_oauth_updated", actions.Subject{Type: "platform"}, nil); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "OAuth apps saved.")

	return web.RedirectRoute("git-providers.index")
}
