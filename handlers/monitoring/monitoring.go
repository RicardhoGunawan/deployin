package monitoring

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

// Show charts the panel's own server; the page polls /servers/local/metrics itself.
func Show(r *web.Request) *web.Response {
	return inertia.Render("Monitoring/Show", inertia.Props{})
}
