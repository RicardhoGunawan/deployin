package gitproviderbranches

import (
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/gitprovider"
	"app/models"
)

type Filters struct {
	Repo string `json:"repo"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Repo, rule.Required, rule.Max(255), rule.Regex(gitprovider.RepoNamePattern), rule.NotRegex(`(^|/)\.\.(/|$)`)))
}

// Index lists a repository's branches, for the branch picker.
func Index(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	provider, err := models.TeamGitProviders(m.TeamID).FromRoute(r, "git_provider")
	if err != nil {
		return web.Fail(err)
	}
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}

	client, err := actions.ProviderClient(r, &provider)
	if err != nil {
		return web.JSON(map[string]string{"message": "The provider's sign-in expired; reconnect it in Settings → Git."}).WithStatus(http.StatusBadGateway)
	}
	branches, err := client.Branches(r, filters.Repo)
	if err != nil {
		message := "Couldn't list the branches."
		if errors.Is(err, gitprovider.ErrUnauthorized) {
			message = "The provider rejected the token; reconnect it in Settings → Git."
		}
		return web.JSON(map[string]string{"message": message}).WithStatus(http.StatusBadGateway)
	}

	return web.JSON(map[string]any{"data": branches})
}
