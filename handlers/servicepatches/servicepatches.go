package servicepatches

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

type PatchForm struct {
	Type     string `json:"type"`
	FilePath string `json:"file_path"`
	Content  string `json:"content"`
	Enabled  bool   `json:"enabled"`
}

// FilePath stays relative to the repository root and out of .git; the build also writes through an os.Root.
func (f *PatchForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Type, rule.Required, rule.In(models.PatchCreate, models.PatchUpdate, models.PatchDelete)),
		rule.Field(&f.FilePath, rule.Required, rule.Max(255), rule.Regex(`^[A-Za-z0-9._@+-][A-Za-z0-9._@+/-]*$`),
			rule.NotRegex(`(^|/)\.\.?(/|$)`), rule.NotRegex(`^\.git(/|$)`), rule.NotRegex(`//|/$`)),
		rule.Field(&f.Content, rule.Max(1<<20)),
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
	if service.SourceType != models.SourceGit && service.SourceType != models.SourceDrop {
		return web.Invalid("file_path", "Patches change code the platform builds, from GitHub or an upload.")
	}
	form, err := r.Validate[PatchForm]()
	if err != nil {
		return web.Fail(err)
	}
	taken, err := model.Query[models.ServicePatch]().WhereEq("service_id", service.ID).WhereEq("file_path", form.FilePath).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if taken {
		return web.Invalid("file_path", "This file already has a patch; edit that one.")
	}

	patch := models.ServicePatch{ServiceID: service.ID, Type: form.Type, FilePath: form.FilePath, Content: form.Content, Enabled: form.Enabled}
	if err := model.Create(r, &patch); err != nil {
		return web.Fail(err)
	}

	return changed(r, m, &service, "patch.created", &patch)
}

// Update keeps the path: a patch belongs to one file, so moving it is a delete and a new patch.
func Update(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	patch, err := models.TeamServicePatches(m.TeamID).With("service").FromRoute(r, "patch")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[PatchForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &patch, db.Values{"type": form.Type, "content": form.Content, "enabled": form.Enabled}); err != nil {
		return web.Fail(err)
	}

	return changed(r, m, patch.Service, "patch.updated", &patch)
}

func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	patch, err := models.TeamServicePatches(m.TeamID).With("service").FromRoute(r, "patch")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &patch); err != nil {
		return web.Fail(err)
	}

	return changed(r, m, patch.Service, "patch.deleted", &patch)
}

func changed(r *web.Request, m *models.Membership, service *models.Service, action string, patch *models.ServicePatch) *web.Response {
	return actions.ServiceChanged(r, m, service, action, map[string]any{"file": patch.FilePath, "type": patch.Type, "enabled": patch.Enabled})
}
