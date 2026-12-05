package panelupdates

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
)

// Store updates the panel to its newest released image. The panel restarts within a minute or two.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManagePlatform(m)); err != nil {
		return web.Fail(err)
	}

	panel := services.From(r)
	if actions.PanelRepository(panel.PanelImage) == "" || panel.PanelDir == "" {
		return web.Invalid("update", "This panel was built from source. Update it with git pull and sudo ./install.sh.")
	}
	latest, err := models.Setting(r, models.SettingLatestVersion)
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "platform.updated", actions.Subject{Type: "settings", ID: "panel"},
		map[string]any{"from": actions.Version, "to": latest}); err != nil {
		return web.Fail(err)
	}
	if err := panel.Docker.UpdatePanel(r, panel.PanelImage, panel.PanelDir); err != nil {
		return web.Invalid("update", "The update didn't start: "+err.Error())
	}
	inertia.Flash(r, "toast", "Updating. The panel restarts in a minute or two; reload the page then.")

	return web.RedirectRoute("settings.show")
}
