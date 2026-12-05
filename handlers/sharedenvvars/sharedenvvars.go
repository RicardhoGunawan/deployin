package sharedenvvars

import (
	"context"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/envvars"
	"app/models"
)

type NewSharedEnvVar struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	IsSecret bool   `json:"is_secret"`
}

func (f *NewSharedEnvVar) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Key, rule.Required, rule.Max(255), rule.Regex(`^[A-Za-z_][A-Za-z0-9_]*$`)),
		rule.Field(&f.Value, rule.Max(32768), rule.Regex(`^[^\r\n]*$`)),
	)
}

// Store adds or replaces a variable every service of the environment gets.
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
	form, err := r.Validate[NewSharedEnvVar]()
	if err != nil {
		return web.Fail(err)
	}

	row := models.SharedEnvVar{EnvironmentID: environment.ID, Key: form.Key, Value: crypt.NewEncrypted(form.Value), IsSecret: form.IsSecret}
	if _, err := model.Upsert(r, []models.SharedEnvVar{row}, []string{"environment_id", "key"}, "value", "is_secret"); err != nil {
		return web.Fail(err)
	}

	return changed(r, m, &environment, "shared_env.updated", form.Key)
}

type SharedEnv struct {
	Env string `json:"env"`
}

func (f *SharedEnv) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Env, rule.Max(262144)))
}

// Update replaces the environment's plain variables with the pasted KEY=value lines; secret ones stay as they are
// unless a line names them, which makes them plain.
func Update(r *web.Request) *web.Response {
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
	form, err := r.Validate[SharedEnv]()
	if err != nil {
		return web.Fail(err)
	}
	vars, err := envvars.ParseDotenv(form.Env)
	if err != nil {
		return web.Invalid("env", err.Error())
	}

	rows := make([]models.SharedEnvVar, 0, len(vars))
	keys := make([]string, 0, len(vars))
	for key, value := range vars {
		rows = append(rows, models.SharedEnvVar{EnvironmentID: environment.ID, Key: key, Value: crypt.NewEncrypted(value)})
		keys = append(keys, key)
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		stale := model.Query[models.SharedEnvVar]().WhereEq("environment_id", environment.ID).WhereEq("is_secret", false)
		if len(keys) > 0 {
			stale = stale.WhereNotIn("key", keys)
		}
		if _, err := stale.Delete(ctx); err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		_, err := model.Upsert(ctx, rows, []string{"environment_id", "key"}, "value", "is_secret")
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	return changed(r, m, &environment, "shared_env.updated", strings.Join(keys, ","))
}

func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	variable, err := models.TeamSharedEnvVars(m.TeamID).With("environment").FromRoute(r, "shared_env_var")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &variable); err != nil {
		return web.Fail(err)
	}

	return changed(r, m, variable.Environment, "shared_env.deleted", variable.Key)
}

// changed marks every service of the environment for redeploy, since each one gets the shared variables.
func changed(r *web.Request, m *models.Membership, environment *models.Environment, action, key string) *web.Response {
	if _, err := model.Query[models.Service]().WhereEq("environment_id", environment.ID).Update(r, db.Values{"needs_redeploy": true}); err != nil {
		return web.Fail(err)
	}
	err := actions.Audit(r, m.TeamID, action, actions.Subject{Type: "environment", ID: environment.ID.String()}, map[string]any{"key": key})
	if err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("projects.show", "project", environment.ProjectID)
}
