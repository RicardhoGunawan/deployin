// Package githubappinstallations records where the team's GitHub App was installed.
package githubappinstallations

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/gitprovider"
	"app/handlers/githubapps"
	"app/models"
)

type Setup struct {
	InstallationID int64 `json:"installation_id"`
}

func (f *Setup) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.InstallationID, rule.Min(1)))
}

// Store is GitHub's redirect after an install or a change of granted repositories. The id comes from the browser,
// so it's only accepted for the team's app that can actually see that installation with its own key.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}
	params, err := r.Query[Setup]()
	if err != nil {
		return web.Fail(err)
	}
	back, _ := r.Session().Pull[string](githubapps.ReturnKey)
	done := func(message string) *web.Response {
		inertia.Flash(r, "toast", message)
		if back != "" {
			return web.Redirect(back)
		}
		return web.RedirectRoute("git-providers.index")
	}
	if params.InstallationID == 0 {
		return done("GitHub didn't report an installation.")
	}

	apps, err := models.TeamGitProviders(m.TeamID).WhereNotNull("app_id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, provider := range apps {
		account, err := gitprovider.App{ID: *provider.AppID, PrivateKey: provider.PrivateKey.Value}.Installation(r, params.InstallationID)
		if err != nil {
			continue
		}
		err = model.Update(r, &provider, db.Values{"installation_id": params.InstallationID, "username": account, "name": "GitHub @" + account, "token_expires_at": nil})
		if err != nil {
			return web.Fail(err)
		}
		if err := actions.Audit(r, m.TeamID, "git_provider.installed", actions.Subject{Type: "git_provider", ID: provider.ID.String()}, map[string]any{"account": account}); err != nil {
			return web.Fail(err)
		}
		return done("GitHub connected as " + account + ". Pick a repository.")
	}

	return done("That installation doesn't belong to this team's GitHub App.")
}
