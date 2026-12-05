package servermetrics

import (
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/servicemetrics"
	"app/models"
)

// Show returns a host's samples: "local" for this server, or one of the team's servers.
func Show(r *web.Request) *web.Response {
	target := r.PathValue("server")
	if target != actions.LocalServer {
		m, err := models.CurrentMembership(r)
		if err != nil {
			return web.Fail(err)
		}
		server, err := models.TeamServers(m.TeamID).FromRoute(r, "server")
		if err != nil {
			return web.Fail(err)
		}
		target = server.ID.String()
	}

	filters, err := r.Query[servicemetrics.Filters]()
	if err != nil {
		return web.Fail(err)
	}

	samples, err := actions.MetricSeries(r, "server", target, filters.Range)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"samples": samples})
}
