package servicedetails

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Details struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

func (f *Details) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(60)),
		rule.Field(&f.Description, rule.Max(500)),
	)
}

// Update renames the service for people only: app_name pins the hostname and containers to the old name, so nothing
// that reaches the service breaks.
func Update(r *web.Request) *web.Response {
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
	form, err := r.Validate[Details]()
	if err != nil {
		return web.Fail(err)
	}

	old := service.Name
	err = model.Update(r, &service, db.Values{"name": form.Name, "description": form.Description, "app_name": service.TechnicalName()})
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.Audit(r, m.TeamID, "service.renamed", actions.Subject{Type: "service", ID: service.ID.String()}, map[string]any{"from": old, "to": form.Name}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("services.show", "service", service.ID)
}
