package servicerestarts

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Store(r *web.Request) *web.Response {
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

	err = actions.RestartService(r, &service)
	if errors.Is(err, actions.ErrNotDeployed) {
		return web.Invalid("service", err.Error())
	}
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "service.restarted", actions.Subject{Type: "service", ID: service.ID.String()}, nil); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Service restarted.")

	return web.RedirectRoute("services.show", "service", service.ID)
}
