package platformbackups

import (
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type PlatformBackup struct {
	DestinationID int64 `json:"destination_id"`
}

func (f *PlatformBackup) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.DestinationID, rule.Required))
}

// Store backs up the platform database now to the chosen destination and makes it the destination of the daily backup.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManagePlatform(m)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[PlatformBackup]()
	if err != nil {
		return web.Fail(err)
	}

	destination, err := models.TeamDestinations(m.TeamID).WhereEq("id", form.DestinationID).First(r)
	if err != nil {
		return web.Invalid("destination_id", "Choose one of your destinations.")
	}

	if err := models.SetSetting(r, actions.PlatformBackupSetting, strconv.FormatInt(destination.ID, 10)); err != nil {
		return web.Fail(err)
	}
	backup, err := actions.StartBackup(r, m.TeamID, nil, &destination, "manual")
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "platform.backup_started", actions.Subject{Type: "backup", ID: strconv.FormatInt(backup.ID, 10)}, nil); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Platform backup started. It also runs daily at 03:00 UTC.")

	return web.RedirectRoute("backups.index")
}
