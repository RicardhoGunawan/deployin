package serverhostkeys

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
)

// Destroy forgets the pinned host key (after a reinstall), so the next validation trusts the new one.
func Destroy(r *web.Request) *web.Response {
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

	services.From(r).Tunnels.Close(server.ID.String())
	if err := model.Update(r, &server, db.Values{"host_key": nil, "status": models.ServerPending}); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "server.host_key_reset", actions.Subject{Type: "server", ID: server.ID.String()}, map[string]any{"old": server.HostKey}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("servers.show", "server", server.ID)
}
