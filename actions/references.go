package actions

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"strconv"

	"go.laravel.com/model"

	"app/models"
)

// A reference such as ${{postgres.DATABASE_URL}} or ${{environment.API_KEY}} (or the older ${{shared.API_KEY}}) is replaced at deploy time with that
// variable of a service of the same environment, or of the environment's shared variables.
var referencePattern = regexp.MustCompile(`\$\{\{\s*([A-Za-z0-9-]+)\.([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)

// ServiceEnv returns the service's variables with the environment's shared ones beneath them and references resolved.
func ServiceEnv(ctx context.Context, svc *models.Service, buildTime bool) (map[string]string, error) {
	shared, err := model.Query[models.SharedEnvVar]().WhereEq("environment_id", svc.EnvironmentID).Get(ctx)
	if err != nil {
		return nil, err
	}
	siblings, err := model.Query[models.Service]().With("env_vars").WhereEq("environment_id", svc.EnvironmentID).Get(ctx)
	if err != nil {
		return nil, err
	}

	env := map[string]string{}
	if !buildTime {
		for _, v := range shared {
			env[v.Key] = v.Value.Value
		}
	}
	maps.Copy(env, envMap(svc, buildTime))

	sources := referenceSources(shared, siblings)
	for key, value := range env {
		resolved, err := resolveReferences(value, sources)
		if err != nil {
			return nil, fmt.Errorf("variable %s: %w", key, err)
		}
		env[key] = resolved
	}

	return env, nil
}

// referenceSources maps "shared" and each service's hostname to the variables others may reference: its runtime
// variables, plus HOST and PORT, and DATABASE_URL for a database.
func referenceSources(shared []models.SharedEnvVar, siblings []models.Service) map[string]map[string]string {
	sources := map[string]map[string]string{"shared": {}}
	for _, v := range shared {
		sources["shared"][v.Key] = v.Value.Value
	}
	sources["environment"] = sources["shared"]

	for i := range siblings {
		svc := &siblings[i]
		vars := envMap(svc, false)
		vars["HOST"] = svc.Hostname()
		if svc.InternalPort != nil {
			vars["PORT"] = strconv.FormatInt(*svc.InternalPort, 10)
		}
		if engine, ok := svc.Engine(); ok {
			vars["PORT"] = strconv.FormatInt(engine.Port, 10)
			vars["DATABASE_URL"] = engine.URL(envMap(svc, false), svc.Hostname())
		}
		sources[svc.Hostname()] = vars
	}

	return sources
}

// resolveReferences makes one pass: a referenced value is used as it is, without resolving references inside it.
func resolveReferences(value string, sources map[string]map[string]string) (string, error) {
	var missing error
	resolved := referencePattern.ReplaceAllStringFunc(value, func(ref string) string {
		parts := referencePattern.FindStringSubmatch(ref)
		if v, ok := sources[parts[1]][parts[2]]; ok {
			return v
		}
		if missing == nil {
			missing = fmt.Errorf("%s doesn't match a variable of this environment", ref)
		}
		return ref
	})

	return resolved, missing
}
