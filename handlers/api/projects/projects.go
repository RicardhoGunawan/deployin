package projects

import (
	"go.laravel.com/web"

	"app/models"
)

func Index(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	projects, err := models.TeamProjects(m.TeamID).With("environments").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": projects})
}
