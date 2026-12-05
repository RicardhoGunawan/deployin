package proxies

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Store (re)starts this server's Traefik with the current settings. Sites go offline for the few seconds it takes.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManagePlatform(m)); err != nil {
		return web.Fail(err)
	}

	token, err := models.SecretSetting(r, models.SettingCloudflareToken)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.StartProxy(r); err != nil {
		return web.Invalid("proxy", "The proxy didn't start: "+err.Error())
	}

	if err := actions.Audit(r, m.TeamID, "platform.proxy_restarted", actions.Subject{Type: "settings", ID: "proxy"}, map[string]any{"dns_challenge": token != ""}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "The proxy is running.")

	return web.RedirectRoute("settings.show")
}
