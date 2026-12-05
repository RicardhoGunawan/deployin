package schedules

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
)

// Index lists the scheduled tasks of every service of the team.
func Index(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	tasks, err := models.TeamScheduledTasks(m.TeamID).With("service.environment.project").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Schedules/Index", inertia.Props{"tasks": tasks})
}
