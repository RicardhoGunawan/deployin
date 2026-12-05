package servicebackups

import (
	"errors"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/platformbackups"
	"app/models"
)

type NewBackup = platformbackups.PlatformBackup

// Store backs up a database service now.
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

	form, err := r.Validate[NewBackup]()
	if err != nil {
		return web.Fail(err)
	}

	destination, err := models.TeamDestinations(m.TeamID).WhereEq("id", form.DestinationID).First(r)
	if err != nil {
		return web.Invalid("destination_id", "Choose one of your destinations.")
	}

	backup, err := actions.StartBackup(r, m.TeamID, &service, &destination, "manual")
	if errors.Is(err, actions.ErrNotBackupable) {
		return web.Invalid("destination_id", err.Error())
	}
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "backup.started", actions.Subject{Type: "backup", ID: strconv.FormatInt(backup.ID, 10)}, map[string]any{"service": service.ID}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Backup started.")

	return web.RedirectRoute("services.show", "service", service.ID)
}
