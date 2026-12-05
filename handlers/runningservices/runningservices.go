package runningservices

import (
	"context"
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	return power(r, actions.StartService, "service.started", "Service started.")
}

func Destroy(r *web.Request) *web.Response {
	return power(r, actions.StopService, "service.stopped", "Service stopped.")
}

func power(r *web.Request, action func(context.Context, *models.Service) error, audit, toast string) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}

	service, err := models.TeamServices(m.TeamID).FromRoute(r, "service")
	if err != nil {
		return web.Fail(err)
	}

	err = action(r, &service)
	if errors.Is(err, actions.ErrNotDeployed) {
		return web.Invalid("service", err.Error())
	}
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, audit, actions.Subject{Type: "service", ID: service.ID.String()}, nil); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", toast)

	return web.RedirectRoute("services.show", "service", service.ID)
}
