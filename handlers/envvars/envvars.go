package envvars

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
	"app/models"
)

const keyPattern = `^[A-Za-z_][A-Za-z0-9_]*$`

// NewEnvVars takes one key and value, or a pasted .env file in Dotenv.
type NewEnvVars struct {
	Key         string `json:"key"`
	Value       string `json:"value"`
	IsSecret    bool   `json:"is_secret"`
	IsBuildTime bool   `json:"is_build_time"`
	Dotenv      string `json:"dotenv"`
}

func (f *NewEnvVars) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Key, rule.Max(255), rule.Regex(keyPattern)),
		rule.Field(&f.Value, rule.Max(32768), rule.Regex(`^[^\r\n]*$`)),
		rule.Field(&f.Dotenv, rule.Max(262144)),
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

	form, err := r.Validate[NewEnvVars]()
	if err != nil {
		return web.Fail(err)
	}

	vars := map[string]string{}
	switch {
	case form.Dotenv != "":
		if vars, err = ParseDotenv(form.Dotenv); err != nil {
			return web.Invalid("dotenv", err.Error())
		}
	case form.Key != "":
		vars[form.Key] = form.Value
	default:
		return web.Invalid("key", "The key field is required.")
	}

	rows := make([]models.EnvVar, 0, len(vars))
	keys := make([]string, 0, len(vars))
	for key, value := range vars {
		rows = append(rows, models.EnvVar{ServiceID: service.ID, Key: key, Value: crypt.NewEncrypted(value), IsSecret: form.IsSecret, IsBuildTime: form.IsBuildTime})
		keys = append(keys, key)
	}
	if _, err := model.Upsert(r, rows, []string{"service_id", "key"}, "value", "is_secret", "is_build_time"); err != nil {
		return web.Fail(err)
	}

	return changed(r, m, &service, "env.updated", keys)
}

// Env is the Environment tab: plain runtime variables and build arguments as KEY=value lines.
type Env struct {
	Env       string `json:"env"`
	BuildArgs string `json:"build_args"`
}

func (f *Env) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Env, rule.Max(262144)),
		rule.Field(&f.BuildArgs, rule.Max(262144)),
	)
}

// Update replaces the service's plain variables with the two text blocks; secret ones stay unless a line names them.
func Update(r *web.Request) *web.Response {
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
	form, err := r.Validate[Env]()
	if err != nil {
		return web.Fail(err)
	}
	runtime, err := ParseDotenv(form.Env)
	if err != nil {
		return web.Invalid("env", err.Error())
	}
	build, err := ParseDotenv(form.BuildArgs)
	if err != nil {
		return web.Invalid("build_args", err.Error())
	}

	rows := make([]models.EnvVar, 0, len(runtime)+len(build))
	keys := make([]string, 0, cap(rows))
	for key, value := range runtime {
		if _, twice := build[key]; twice {
			return web.Invalid("build_args", key+" is already a runtime variable.")
		}
		rows = append(rows, models.EnvVar{ServiceID: service.ID, Key: key, Value: crypt.NewEncrypted(value)})
		keys = append(keys, key)
	}
	for key, value := range build {
		rows = append(rows, models.EnvVar{ServiceID: service.ID, Key: key, Value: crypt.NewEncrypted(value), IsBuildTime: true})
		keys = append(keys, key)
	}

	err = db.Transaction(r, func(ctx context.Context) error {
		stale := model.Query[models.EnvVar]().WhereEq("service_id", service.ID).WhereEq("is_secret", false)
		if len(keys) > 0 {
			stale = stale.WhereNotIn("key", keys)
		}
		if _, err := stale.Delete(ctx); err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		_, err := model.Upsert(ctx, rows, []string{"service_id", "key"}, "value", "is_secret", "is_build_time")
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	return changed(r, m, &service, "env.updated", keys)
}

func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}

	envVar, err := models.TeamEnvVars(m.TeamID).With("service").FromRoute(r, "env_var")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &envVar); err != nil {
		return web.Fail(err)
	}

	return changed(r, m, envVar.Service, "env.deleted", []string{envVar.Key})
}

func changed(r *web.Request, m *models.Membership, service *models.Service, action string, keys []string) *web.Response {
	if err := model.Update(r, service, db.Values{"needs_redeploy": true}); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, action, actions.Subject{Type: "service", ID: service.ID.String()}, map[string]any{"keys": keys}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("services.show", "service", service.ID)
}

// ParseDotenv reads KEY=value lines, skipping blanks and comments.
func ParseDotenv(text string) (map[string]string, error) {
	vars := map[string]string{}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		key = strings.TrimSpace(key)
		if !ok || !validKey(key) {
			return nil, &lineError{line}
		}

		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		vars[key] = value
	}

	return vars, nil
}

func validKey(key string) bool {
	if key == "" || (key[0] >= '0' && key[0] <= '9') {
		return false
	}

	return strings.IndexFunc(key, func(c rune) bool {
		return !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9')
	}) == -1
}

type lineError struct{ line string }

func (e *lineError) Error() string {
	key, _, _ := strings.Cut(e.line, "=")

	return "Invalid line starting with " + strings.TrimSpace(key) + ": use KEY=value."
}
