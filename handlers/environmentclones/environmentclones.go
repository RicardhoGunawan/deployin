package environmentclones

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type NewClone struct {
	Name string `json:"name"`
}

func (f *NewClone) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(60)))
}

func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	source, err := models.TeamEnvironments(m.TeamID).FromRoute(r, "environment")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewClone]()
	if err != nil {
		return web.Fail(err)
	}
	exists, err := model.Query[models.Environment]().WhereEq("project_id", source.ProjectID).WhereEq("name", form.Name).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if exists {
		return web.Invalid("name", "The project already has an environment with this name.")
	}

	clone, err := actions.CloneEnvironment(r, &source, form.Name)
	if err != nil {
		return web.Fail(err)
	}
	err = actions.Audit(r, m.TeamID, "environment.cloned", actions.Subject{Type: "environment", ID: clone.ID.String()}, map[string]any{"from": source.ID.String()})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Environment copied. Databases start empty; deploy it when you're ready.")

	return web.RedirectRoute("projects.show", "project", source.ProjectID)
}
