package volumebackupruns

import (
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Store archives the volume now, outside its schedule.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	vb, err := models.TeamVolumeBackups(m.TeamID).With("destination").FromRoute(r, "volume_backup")
	if err != nil {
		return web.Fail(err)
	}
	backup, err := actions.StartVolumeBackup(r, &vb, "manual")
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.Audit(r, m.TeamID, "backup.started", actions.Subject{Type: "backup", ID: strconv.FormatInt(backup.ID, 10)}, map[string]any{"service": vb.ServiceID, "volume_backup": vb.Name}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Volume backup started.")

	return web.RedirectRoute("services.show", "service", vb.ServiceID)
}
