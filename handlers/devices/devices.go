package devices

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/account"
	"app/models"
)

// Index lists the browsers and devices signed in to the current user's account.
func Index(r *web.Request) *web.Response {
	devices, err := account.Devices(r, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Sessions/Index", inertia.Props{"devices": devices})
}
