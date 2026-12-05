package domaindns

import (
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Show checks whether the domain's DNS points at the server its service runs on.
func Show(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	domain, err := models.TeamDomains(m.TeamID).With("service").FromRoute(r, "domain")
	if err != nil {
		return web.Fail(err)
	}

	check, err := actions.CheckDNS(r, &domain, domain.Service)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(check)
}
