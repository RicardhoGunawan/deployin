package serverbootstraps

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Store installs Docker (when missing) and the Traefik proxy on the server, in the background.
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

	if err := actions.StartBootstrap(r, &server); err != nil {
		return web.Invalid("server", err.Error())
	}

	if err := actions.Audit(r, m.TeamID, "server.bootstrap_started", actions.Subject{Type: "server", ID: server.ID.String()}, nil); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("servers.show", "server", server.ID)
}
