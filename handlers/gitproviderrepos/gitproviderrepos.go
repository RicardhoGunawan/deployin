package gitproviderrepos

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
	Search string `json:"q"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Search, rule.Max(100)))
}

// Index lists the repositories the provider's token can see, for the repository picker.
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
	repos, err := client.Repos(r, filters.Search)
	if err != nil {
		return providerError(err)
	}

	return web.JSON(map[string]any{"data": repos})
}

func providerError(err error) *web.Response {
	message := "Couldn't reach the provider."
	if errors.Is(err, gitprovider.ErrUnauthorized) {
		message = "The provider rejected the token; reconnect it in Settings → Git."
	}

	return web.JSON(map[string]string{"message": message}).WithStatus(http.StatusBadGateway)
}
