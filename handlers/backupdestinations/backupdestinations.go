package backupdestinations

import (
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type NewDestination struct {
	Type            string `json:"type"`
	Name            string `json:"name"`
	Root            string `json:"root"`
	Bucket          string `json:"bucket"`
	Region          string `json:"region"`
	Endpoint        string `json:"endpoint"`
	PathStyle       bool   `json:"path_style"`
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`
}

func (f *NewDestination) Rules() validation.Rules {
	local := f.Type == string(models.DestinationLocal)
	s3 := f.Type == string(models.DestinationS3)

	return validation.For(f,
		rule.Field(&f.Type, rule.Required, rule.In(string(models.DestinationLocal), string(models.DestinationS3))),
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Root, rule.When(local, rule.Required), rule.Max(500), rule.Regex(`^(/[A-Za-z0-9_][A-Za-z0-9._-]*)+/?$`)),
		rule.Field(&f.Bucket, rule.When(s3, rule.Required), rule.Max(255), rule.Regex(`^[a-z0-9][a-z0-9.-]*$`)),
		rule.Field(&f.Region, rule.Max(100), rule.Regex(`^[a-z0-9-]*$`)),
		rule.Field(&f.Endpoint, rule.Max(500), rule.URLSchemes("https")),
		rule.Field(&f.AccessKeyID, rule.Max(255)),
		rule.Field(&f.SecretAccessKey, rule.Max(255)),
	)
}

func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[NewDestination]()
	if err != nil {
		return web.Fail(err)
	}

	destination := models.BackupDestination{
		TeamID: m.TeamID,
		Type:   models.DestinationType(form.Type),
		Name:   form.Name,
		Config: crypt.NewEncrypted(models.DestinationConfig{
			Root: form.Root, Bucket: form.Bucket, Region: form.Region, Endpoint: form.Endpoint, PathStyle: form.PathStyle,
			AccessKeyID: form.AccessKeyID, SecretAccessKey: form.SecretAccessKey,
		}),
	}
	if err := model.Create(r, &destination); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "backup_destination.created", subject(&destination), map[string]any{"type": form.Type}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("backups.index")
}

func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}

	destination, err := models.TeamDestinations(m.TeamID).FromRoute(r, "backup_destination")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &destination); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "backup_destination.deleted", subject(&destination), nil); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("backups.index")
}

func subject(d *models.BackupDestination) actions.Subject {
	return actions.Subject{Type: "backup_destination", ID: strconv.FormatInt(d.ID, 10)}
}
