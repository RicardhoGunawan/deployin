package servicestats

import (
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Show(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	service, err := models.TeamServices(m.TeamID).FromRoute(r, "service")
	if err != nil {
		return web.Fail(err)
	}
	if service.ContainerName == nil || service.Status != models.ServiceRunning {
		return web.JSON(map[string]any{"stats": nil})
	}

	engine, err := actions.EngineFor(r, &service)
	if err != nil {
		return web.Fail(err)
	}
	stats, err := engine.Stats(r, *service.ContainerName)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"stats": stats})
}
