package backuppolicies

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Policy struct {
	DestinationID int64  `json:"destination_id"`
	Frequency     string `json:"frequency"`
	Keep          int64  `json:"keep"`
	Enabled       bool   `json:"enabled"`
}

func (f *Policy) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.DestinationID, rule.Required),
		rule.Field(&f.Frequency, rule.Required, rule.In("hourly", "daily", "weekly")),
		rule.Field(&f.Keep, rule.Required, rule.Between(1, 365)),
	)
}

// Update creates or replaces the database's backup schedule.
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
	if _, ok := service.Engine(); !ok {
		return web.Invalid("destination_id", "Only databases have backup schedules.")
	}

	form, err := r.Validate[Policy]()
	if err != nil {
		return web.Fail(err)
	}
	if owned, err := models.TeamDestinations(m.TeamID).WhereEq("id", form.DestinationID).Exists(r); err != nil || !owned {
		return web.Invalid("destination_id", "Choose one of your destinations.")
	}

	policy := models.BackupPolicy{ServiceID: service.ID, DestinationID: form.DestinationID, Frequency: form.Frequency, Keep: form.Keep, Enabled: form.Enabled}
	if _, err := model.Upsert(r, []models.BackupPolicy{policy}, []string{"service_id"}, "destination_id", "frequency", "keep", "enabled"); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "backup_policy.updated", actions.Subject{Type: "service", ID: service.ID.String()}, map[string]any{"frequency": form.Frequency, "keep": form.Keep, "enabled": form.Enabled}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("services.show", "service", service.ID)
}
