package templates

import (
	"errors"
	"slices"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type NewFromTemplate struct {
	Template string     `json:"template"`
	Name     string     `json:"name"`
	ServerID *uuid.UUID `json:"server_id"`
}

func (f *NewFromTemplate) Rules() validation.Rules {
	slugs := make([]string, 0, len(actions.Templates))
	for _, t := range actions.Templates {
		slugs = append(slugs, t.Slug)
	}
	slices.Sort(slugs)

	return validation.For(f,
		rule.Field(&f.Template, rule.Required, rule.In(slugs...)),
		rule.Field(&f.Name, rule.Required, rule.Max(60)),
	)
}

// Store adds a one-click app to the environment.
func Store(r *web.Request) *web.Response {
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

	form, err := r.Validate[NewFromTemplate]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.EnsureHostnameFree(r, environment.ID, form.Name); errors.Is(err, actions.ErrHostnameTaken) {
		return web.Invalid("name", err.Error())
	} else if err != nil {
		return web.Fail(err)
	}
	if form.ServerID != nil {
		if owned, err := models.TeamServers(m.TeamID).WhereEq("id", *form.ServerID).Exists(r); err != nil || !owned {
			return web.Invalid("server_id", "Choose one of your team's servers.")
		}
	}

	service, err := actions.CreateFromTemplate(r, &environment, form.ServerID, form.Name, form.Template, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "service.created", actions.Subject{Type: "service", ID: service.ID.String()}, map[string]any{"template": form.Template}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("services.show", "service", service.ID)
}
