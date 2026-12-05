package environmentdeployments

import (
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Store deploys every service of the environment.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	environment, err := models.TeamEnvironments(m.TeamID).FromRoute(r, "environment")
	if err != nil {
		return web.Fail(err)
	}

	queued, deployErr := actions.DeployEnvironment(r, &environment, models.CurrentUser(r))
	if err := actions.Audit(r, m.TeamID, "environment.deployed", actions.Subject{Type: "environment", ID: environment.ID.String()}, map[string]any{"queued": queued}); err != nil {
		return web.Fail(err)
	}
	if deployErr != nil {
		return web.Invalid("environment", deployErr.Error())
	}
	inertia.Flash(r, "toast", strconv.Itoa(queued)+" deployments queued.")

	return web.RedirectRoute("projects.show", "project", environment.ProjectID)
}
