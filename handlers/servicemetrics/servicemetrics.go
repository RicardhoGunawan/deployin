package servicemetrics

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Filters struct {
	Range string `json:"range"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Range, rule.In("1h", "24h", "7d", "30d")))
}

func Show(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	service, err := models.TeamServices(m.TeamID).FromRoute(r, "service")
	if err != nil {
		return web.Fail(err)
	}

	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}

	samples, err := actions.MetricSeries(r, "service", service.ID.String(), filters.Range)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"samples": samples})
}
