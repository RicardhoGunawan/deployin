package backuprestores

import (
	"errors"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Confirmation struct {
	Confirm string `json:"confirm"`
}

func (f *Confirmation) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Confirm, rule.Required))
}

// Store overwrites the database with the backup once the user has typed the database's name.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}

	backup, err := models.TeamBackups(m.TeamID).With("service").FromRoute(r, "backup")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[Confirmation]()
	if err != nil {
		return web.Fail(err)
	}
	if backup.Service == nil || form.Confirm != backup.Service.Name {
		return web.Invalid("confirm", "Type the database's name to confirm.")
	}

	err = actions.StartRestore(r, &backup)
	if errors.Is(err, actions.ErrNotRestorable) || errors.Is(err, actions.ErrRestoreRunning) {
		return web.Invalid("confirm", err.Error())
	}
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "backup.restore_started", actions.Subject{Type: "backup", ID: strconv.FormatInt(backup.ID, 10)}, map[string]any{"service": backup.Service.ID}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Restore started. The database's current data is being replaced.")

	return web.RedirectRoute("services.show", "service", backup.Service.ID)
}
