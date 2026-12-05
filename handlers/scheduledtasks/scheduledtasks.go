package scheduledtasks

import (
	"context"
	"errors"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/cron"
	"app/models"
)

type TaskForm struct {
	Name           string  `json:"name"`
	Cron           string  `json:"cron"`
	Command        string  `json:"command"`
	ComposeService *string `json:"compose_service"`
	Enabled        bool    `json:"enabled"`
}

func (f *TaskForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.Cron, rule.Required, rule.Max(100), rule.Func(func(_ context.Context, field validation.Field) error {
			if _, err := cron.Parse(field.String()); err != nil {
				return field.Fail(err.Error())
			}
			return nil
		})),
		rule.Field(&f.Command, rule.Required, rule.Max(2000)),
		rule.Field(&f.ComposeService, rule.Max(63)),
	)
}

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

	form, err := r.Validate[TaskForm]()
	if err != nil {
		return web.Fail(err)
	}
	if res := checkComposeService(r, &service, &form); res != nil {
		return res
	}

	task := models.ScheduledTask{ServiceID: service.ID, Name: form.Name, Cron: form.Cron, Command: form.Command, ComposeService: form.ComposeService, Enabled: form.Enabled}
	if err := model.Create(r, &task); err != nil {
		return web.Fail(err)
	}

	return audited(r, m, &service, "scheduled_task.created", &task)
}

func Update(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	task, err := models.TeamScheduledTasks(m.TeamID).With("service").FromRoute(r, "scheduled_task")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[TaskForm]()
	if err != nil {
		return web.Fail(err)
	}
	if res := checkComposeService(r, task.Service, &form); res != nil {
		return res
	}

	err = model.Update(r, &task, db.Values{"name": form.Name, "cron": form.Cron, "command": form.Command, "compose_service": form.ComposeService, "enabled": form.Enabled})
	if err != nil {
		return web.Fail(err)
	}

	return audited(r, m, task.Service, "scheduled_task.updated", &task)
}

func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	task, err := models.TeamScheduledTasks(m.TeamID).With("service").FromRoute(r, "scheduled_task")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &task); err != nil {
		return web.Fail(err)
	}

	return audited(r, m, task.Service, "scheduled_task.deleted", &task)
}

func checkComposeService(r *web.Request, service *models.Service, form *TaskForm) *web.Response {
	if !service.IsCompose() {
		form.ComposeService = nil
		return nil
	}
	var names []string
	if service.ComposeFile != nil {
		var err error
		names, err = actions.ValidateCompose(r, *service.ComposeFile)
		if err != nil && !errors.Is(err, actions.ErrComposeRejected) {
			return web.Fail(err)
		}
	}
	if form.ComposeService == nil || !slices.Contains(names, *form.ComposeService) {
		return web.Invalid("compose_service", "Choose which compose service runs the command.")
	}

	return nil
}

func audited(r *web.Request, m *models.Membership, service *models.Service, action string, task *models.ScheduledTask) *web.Response {
	err := actions.Audit(r, m.TeamID, action, actions.Subject{Type: "service", ID: service.ID.String()},
		map[string]any{"task": task.Name, "cron": task.Cron, "command": task.Command})
	if err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("services.show", "service", service.ID)
}
