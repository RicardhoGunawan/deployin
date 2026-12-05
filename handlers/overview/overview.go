package overview

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
)

// Index lists every service of the team across its projects.
func Index(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	services, err := models.TeamServices(m.TeamID).With("environment.project", "server", "domains").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Overview/Index", inertia.Props{"services": services})
}
