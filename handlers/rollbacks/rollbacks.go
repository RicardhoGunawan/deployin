package rollbacks

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Store redeploys the image of an earlier successful deployment without building it again.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}

	target, err := models.TeamDeployments(m.TeamID).With("service").FromRoute(r, "deployment")
	if err != nil {
		return web.Fail(err)
	}

	deployment, err := actions.Rollback(r, target.Service, &target, models.CurrentUser(r))
	if errors.Is(err, actions.ErrDeploymentInProgress) || errors.Is(err, actions.ErrNotRollbackable) {
		return web.Invalid("deployment", err.Error())
	}
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "service.rolled_back", actions.Subject{Type: "deployment", ID: deployment.ID.String()}, map[string]any{"to": target.ID.String()}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("deployments.show", "deployment", deployment.ID)
}
