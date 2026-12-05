package dashboard

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
)

func Show(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	projects, err := models.TeamProjects(m.TeamID).Count(r)
	if err != nil {
		return web.Fail(err)
	}

	type count struct {
		Status models.ServiceStatus `json:"status"`
		Total  int64                `json:"total"`
	}
	statuses, err := models.TeamServices(m.TeamID).Select("status").SelectRaw("count(*) as total").GroupBy("status").Get[count](r)
	if err != nil {
		return web.Fail(err)
	}

	deployments, err := models.TeamDeployments(m.TeamID).With("service").Latest("created_at").Limit(10).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Dashboard", inertia.Props{
		"projects":    projects,
		"statuses":    statuses,
		"deployments": deployments,
	})
}
