package databases

import (
	"errors"
	"slices"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Names stay plain identifiers, and passwords URL-safe, because both go into the connection URL as they are.
const (
	identifierPattern = `^[A-Za-z_][A-Za-z0-9_]*$`
	passwordPattern   = `^[A-Za-z0-9._~-]*$`
)

type NewDatabase struct {
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	Engine      string     `json:"engine"`
	Image       string     `json:"image"`
	User        string     `json:"database_user"`
	Password    string     `json:"database_password"`
	Database    string     `json:"database_name"`
	ServerID    *uuid.UUID `json:"server_id"`
}

func (f *NewDatabase) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(60)),
		rule.Field(&f.Description, rule.Max(500)),
		rule.Field(&f.Engine, rule.Required, rule.In(models.DatabaseEngineNames()...)),
		rule.Field(&f.Image, rule.Max(255)),
		rule.Field(&f.User, rule.Max(63), rule.Regex(identifierPattern)),
		rule.Field(&f.Database, rule.Max(63), rule.Regex(identifierPattern)),
		rule.Field(&f.Password, rule.Max(128), rule.Regex(passwordPattern)),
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

	environment, err := models.TeamEnvironments(m.TeamID).FromRoute(r, "environment")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[NewDatabase]()
	if err != nil {
		return web.Fail(err)
	}
	if f := form; f.Image != "" && !slices.Contains(models.DatabaseEngines[f.Engine].Images, f.Image) {
		return web.Invalid("image", "Choose one of the offered versions.")
	}
	if len(form.Password) > 0 && len(form.Password) < 8 {
		return web.Invalid("database_password", "The password must be at least 8 characters.")
	}
	if err := actions.EnsureHostnameFree(r, environment.ID, form.Name); errors.Is(err, actions.ErrHostnameTaken) {
		return web.Invalid("name", err.Error())
	} else if err != nil {
		return web.Fail(err)
	}

	if form.ServerID != nil {
		if owned, err := models.TeamServers(m.TeamID).WhereEq("id", *form.ServerID).Exists(r); err != nil || !owned {
			return web.Invalid("server_id", "Choose one of your team's servers.")
		}
	}

	service, err := actions.CreateDatabase(r, &environment, form.ServerID, form.Name, form.Engine, models.CurrentUser(r), actions.DatabaseOptions{
		Image: form.Image, User: form.User, Password: form.Password, Database: form.Database, Description: form.Description,
	})
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "database.created", actions.Subject{Type: "service", ID: service.ID.String()}, map[string]any{"engine": form.Engine}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("services.show", "service", service.ID)
}
