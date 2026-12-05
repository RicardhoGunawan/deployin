package deployments

import (
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Store queues a deployment of the service, as the Deploy button does.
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

	deployment, err := actions.Deploy(r, &service, models.CurrentUser(r), "api")
	if errors.Is(err, actions.ErrDeploymentInProgress) || errors.Is(err, actions.ErrNoSource) {
		return web.JSON(map[string]string{"message": err.Error()}).WithStatus(http.StatusConflict)
	}
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.Audit(r, m.TeamID, "service.deployed", actions.Subject{Type: "deployment", ID: deployment.ID.String()}, map[string]any{"via": "api"}); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": deployment}).WithStatus(http.StatusAccepted)
}

func Show(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	deployment, err := models.TeamDeployments(m.TeamID).FromRoute(r, "deployment")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": deployment})
}
