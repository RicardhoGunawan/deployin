package servervalidations

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Store checks the SSH connection and Docker now, pinning the host key on the first success.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}

	server, err := models.TeamServers(m.TeamID).FromRoute(r, "server")
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.ValidateServer(r, &server); err != nil {
		return web.Invalid("server", "Couldn't connect: "+err.Error())
	}

	inertia.Flash(r, "toast", "Connected.")

	return web.RedirectRoute("servers.show", "server", server.ID)
}
