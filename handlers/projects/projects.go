package projects

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type NewProject struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

func (f *NewProject) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Description, rule.Max(1000)),
	)
}

func Index(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	projects, err := models.TeamProjects(m.TeamID).With("environments.services").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Projects/Index", inertia.Props{"projects": projects})
}

func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[NewProject]()
	if err != nil {
		return web.Fail(err)
	}

	project := models.Project{TeamID: m.TeamID, Name: form.Name, Description: form.Description}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Create(ctx, &project); err != nil {
			return err
		}

		return model.Create(ctx, &models.Environment{ProjectID: project.ID, Name: "production"})
	})
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "project.created", actions.Subject{Type: "project", ID: project.ID.String()}, nil); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("projects.show", "project", project.ID)
}

func Show(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	project, err := models.TeamProjects(m.TeamID).
		WithQuery("environments", func(q *model.Builder[models.Environment]) *model.Builder[models.Environment] {
			return q.OrderBy("created_at")
		}).
		With("environments.services", "environments.shared_env_vars").
		FromRoute(r, "project")
	if err != nil {
		return web.Fail(err)
	}

	servers, err := models.TeamServers(m.TeamID).OrderBy("name").Select("id", "name", "status").Get[struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
	}](r)
	if err != nil {
		return web.Fail(err)
	}

	// Secret values never leave the server; plain ones are shown so they can be checked.
	sharedValues := map[int64]string{}
	for _, environment := range project.Environments {
		for _, v := range environment.SharedEnvVars {
			if !v.IsSecret {
				sharedValues[v.ID] = v.Value.Value
			}
		}
	}

	return inertia.Render("Projects/Show", inertia.Props{
		"project": project, "servers": servers, "templates": actions.Templates, "sharedValues": sharedValues,
		"engines": engineOptions(),
	})
}

func Update(r *web.Request) *web.Response {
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
	form, err := r.Validate[NewProject]()
	if err != nil {
		return web.Fail(err)
	}

	old := project.Name
	if err := model.Update(r, &project, db.Values{"name": form.Name, "description": form.Description}); err != nil {
		return web.Fail(err)
	}
	if err := actions.Audit(r, m.TeamID, "project.updated", actions.Subject{Type: "project", ID: project.ID.String()}, map[string]any{"from": old, "to": form.Name}); err != nil {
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

	project, err := models.TeamProjects(m.TeamID).FromRoute(r, "project")
	if err != nil {
		return web.Fail(err)
	}

	hasServices, err := models.TeamServices(m.TeamID).WhereRelationEq("environment", "project_id", project.ID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if hasServices {
		return web.Invalid("project", "Delete the project's services first.")
	}

	if err := model.Delete(r, &project); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "project.deleted", actions.Subject{Type: "project", ID: project.ID.String()}, map[string]any{"name": project.Name}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("projects.index")
}

// engineOptions tells the Create Database dialog which versions and credentials each engine takes.
func engineOptions() []map[string]any {
	options := []map[string]any{}
	for _, key := range models.DatabaseEngineNames() {
		engine := models.DatabaseEngines[key]
		options = append(options, map[string]any{
			"key": key, "name": engine.Name, "images": engine.Images,
			"user": engine.UserKey != "", "database": engine.DatabaseKey != "",
		})
	}

	return options
}
