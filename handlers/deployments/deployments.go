package deployments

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

	deployment, err := actions.Deploy(r, &service, models.CurrentUser(r), "manual")
	if errors.Is(err, actions.ErrDeploymentInProgress) || errors.Is(err, actions.ErrNoSource) {
		return web.Invalid("deployment", err.Error())
	}
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "service.deployed", actions.Subject{Type: "deployment", ID: deployment.ID.String()}, map[string]any{"image": deployment.Image}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("deployments.show", "deployment", deployment.ID)
}

func Show(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	deployment, err := models.TeamDeployments(m.TeamID).With("service.environment.project").FromRoute(r, "deployment")
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Deployments/Show", inertia.Props{"deployment": deployment})
}
