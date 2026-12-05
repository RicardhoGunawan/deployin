package deploymentcancellations

import (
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

	deployment, err := models.TeamDeployments(m.TeamID).FromRoute(r, "deployment")
	if err != nil {
		return web.Fail(err)
	}

	canceled, err := actions.CancelDeployment(r, &deployment)
	if err != nil {
		return web.Fail(err)
	}
	if !canceled {
		return web.Invalid("deployment", "The deployment has already finished.")
	}

	if err := actions.Audit(r, m.TeamID, "deployment.canceled", actions.Subject{Type: "deployment", ID: deployment.ID.String()}, nil); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Deployment canceled.")

	return web.RedirectRoute("deployments.show", "deployment", deployment.ID)
}
