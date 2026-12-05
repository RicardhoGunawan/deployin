package environments

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type NewEnvironment struct {
	Name string `json:"name" transform:"lowercase"`
}

func (f *NewEnvironment) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(50), rule.Regex(`(?i)^[a-z0-9][a-z0-9-]*$`)))
}

func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}

	project, err := models.TeamProjects(m.TeamID).FromRoute(r, "project")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[NewEnvironment]()
	if err != nil {
		return web.Fail(err)
	}

	exists, err := model.Query[models.Environment]().WhereEq("project_id", project.ID).WhereEq("name", form.Name).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if exists {
		return web.Invalid("name", "The project already has an environment with this name.")
	}

	environment := models.Environment{ProjectID: project.ID, Name: form.Name}
	if err := model.Create(r, &environment); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "environment.created", actions.Subject{Type: "environment", ID: environment.ID.String()}, nil); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("projects.show", "project", project.ID)
}

func Destroy(r *web.Request) *web.Response {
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

	hasServices, err := model.Query[models.Service]().WhereEq("environment_id", environment.ID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if hasServices {
		return web.Invalid("environment", "Delete the environment's services first.")
	}

	if err := model.Delete(r, &environment); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "environment.deleted", actions.Subject{Type: "environment", ID: environment.ID.String()}, map[string]any{"name": environment.Name}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("projects.show", "project", environment.ProjectID)
}
