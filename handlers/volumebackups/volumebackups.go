package volumebackups

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/cron"
	"app/models"
)

type VolumeBackupForm struct {
	Name          string `json:"name"`
	VolumeID      int64  `json:"volume_id"`
	DestinationID int64  `json:"destination_id"`
	Cron          string `json:"cron"`
	Keep          int64  `json:"keep"`
	TurnOff       bool   `json:"turn_off"`
	Enabled       bool   `json:"enabled"`
}

func (f *VolumeBackupForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.VolumeID, rule.Required),
		rule.Field(&f.DestinationID, rule.Required),
		rule.Field(&f.Cron, rule.Required, rule.Max(100), rule.Func(func(_ context.Context, field validation.Field) error {
			if _, err := cron.Parse(field.String()); err != nil {
				return field.Fail(err.Error())
			}
			return nil
		})),
		rule.Field(&f.Keep, rule.Min(1), rule.Max(365)),
	)
}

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
	form, err := r.Validate[VolumeBackupForm]()
	if err != nil {
		return web.Fail(err)
	}
	if res := checkTargets(r, m, &service, &form); res != nil {
		return res
	}

	vb := models.VolumeBackup{
		ServiceID: service.ID, VolumeID: form.VolumeID, DestinationID: form.DestinationID,
		Name: form.Name, Cron: form.Cron, Keep: form.Keep, TurnOff: form.TurnOff, Enabled: form.Enabled,
	}
	if err := model.Create(r, &vb); err != nil {
		return web.Fail(err)
	}

	return changed(r, m, &service, "volume_backup.created", &vb)
}

func Update(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	vb, err := models.TeamVolumeBackups(m.TeamID).With("service").FromRoute(r, "volume_backup")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[VolumeBackupForm]()
	if err != nil {
		return web.Fail(err)
	}
	if res := checkTargets(r, m, vb.Service, &form); res != nil {
		return res
	}
	err = model.Update(r, &vb, db.Values{
		"name": form.Name, "volume_id": form.VolumeID, "destination_id": form.DestinationID,
		"cron": form.Cron, "keep": form.Keep, "turn_off": form.TurnOff, "enabled": form.Enabled,
	})
	if err != nil {
		return web.Fail(err)
	}

	return changed(r, m, vb.Service, "volume_backup.updated", &vb)
}

// Destroy stops the schedule; archives already uploaded stay at the destination.
func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	vb, err := models.TeamVolumeBackups(m.TeamID).With("service").FromRoute(r, "volume_backup")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &vb); err != nil {
		return web.Fail(err)
	}

	return changed(r, m, vb.Service, "volume_backup.deleted", &vb)
}

// checkTargets keeps the volume on this service and the destination in this team.
func checkTargets(r *web.Request, m *models.Membership, service *models.Service, form *VolumeBackupForm) *web.Response {
	ok, err := model.Query[models.ServiceVolume]().WhereEq("service_id", service.ID).WhereEq("id", form.VolumeID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return web.Invalid("volume_id", "Choose one of this service's volumes.")
	}
	ok, err = models.TeamDestinations(m.TeamID).WhereEq("id", form.DestinationID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return web.Invalid("destination_id", "Choose one of your destinations.")
	}

	return nil
}

func changed(r *web.Request, m *models.Membership, service *models.Service, action string, vb *models.VolumeBackup) *web.Response {
	err := actions.Audit(r, m.TeamID, action, actions.Subject{Type: "service", ID: service.ID.String()},
		map[string]any{"name": vb.Name, "volume_id": vb.VolumeID, "destination_id": vb.DestinationID, "cron": vb.Cron})
	if err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("services.show", "service", service.ID)
}
