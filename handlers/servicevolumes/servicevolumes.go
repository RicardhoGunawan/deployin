package servicevolumes

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type NewVolume struct {
	Name      string `json:"name"`
	MountPath string `json:"mount_path"`
}

// MountPath is a path inside the container, never on the host: the volume itself is always a named Docker volume.
func (f *NewVolume) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(40), rule.Regex(`^[a-z0-9][a-z0-9_.-]*$`)),
		rule.Field(&f.MountPath, rule.Required, rule.Max(255), rule.Regex(`^/[A-Za-z0-9._/-]*[A-Za-z0-9._-]$`), rule.NotRegex(`(^|/)\.\.(/|$)`)),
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
	if service.IsCompose() {
		return web.Invalid("name", "Compose services declare their volumes in the compose file.")
	}
	form, err := r.Validate[NewVolume]()
	if err != nil {
		return web.Fail(err)
	}
	taken, err := model.Query[models.ServiceVolume]().WhereEq("service_id", service.ID).
		WhereGroup(func(q *model.Builder[models.ServiceVolume]) *model.Builder[models.ServiceVolume] {
			return q.WhereEq("name", form.Name).OrWhereEq("mount_path", form.MountPath)
		}).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if taken {
		return web.Invalid("name", "This service already has a volume with that name or mount path.")
	}

	volume := models.ServiceVolume{ServiceID: service.ID, Name: form.Name, MountPath: form.MountPath}
	if err := model.Create(r, &volume); err != nil {
		return web.Fail(err)
	}

	return actions.ServiceChanged(r, m, &service, "volume.created", map[string]any{"name": form.Name, "mount_path": form.MountPath})
}

// Destroy only unmounts the volume; its data stays until the service is deleted with its volumes.
func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	volume, err := models.TeamServiceVolumes(m.TeamID).With("service").FromRoute(r, "volume")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &volume); err != nil {
		return web.Fail(err)
	}

	return actions.ServiceChanged(r, m, volume.Service, "volume.deleted", map[string]any{"name": volume.Name})
}
