package backups

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Index shows the team's destinations and, to platform admins, the platform database's backups.
func Index(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	destinations, err := models.TeamDestinations(m.TeamID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	backups, err := models.TeamBackups(m.TeamID).With("service").Latest("created_at").Limit(50).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{"destinations": destinations, "backups": backups, "platform": nil}
	admin, err := auth.Can(r, models.ManagePlatform(m))
	if err != nil {
		return web.Fail(err)
	}
	if admin {
		destination, err := models.Setting(r, actions.PlatformBackupSetting)
		if err != nil {
			return web.Fail(err)
		}
		props["platform"] = map[string]string{"destination_id": destination}
	}

	return inertia.Render("Backups/Index", props)
}
