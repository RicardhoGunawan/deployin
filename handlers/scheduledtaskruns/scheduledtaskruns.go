package scheduledtaskruns

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Store runs the task now.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	task, err := models.TeamScheduledTasks(m.TeamID).FromRoute(r, "scheduled_task")
	if err != nil {
		return web.Fail(err)
	}
	if _, err := actions.StartTaskRun(r, &task, "manual"); err != nil {
		return web.Fail(err)
	}
	if err := actions.Audit(r, m.TeamID, "scheduled_task.run", actions.Subject{Type: "service", ID: task.ServiceID.String()}, map[string]any{"task": task.Name}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("services.show", "service", task.ServiceID)
}
