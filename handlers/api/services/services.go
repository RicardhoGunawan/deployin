package services

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type Filters struct {
	EnvironmentID string `json:"environment_id"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.EnvironmentID, rule.UUID))
}

func Index(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}

	query := models.TeamServices(m.TeamID).OrderBy("name")
	if filters.EnvironmentID != "" {
		query = query.WhereEq("environment_id", filters.EnvironmentID)
	}
	services, err := query.Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": services})
}

func Show(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	service, err := models.TeamServices(m.TeamID).With("domains").FromRoute(r, "service")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": service})
}
