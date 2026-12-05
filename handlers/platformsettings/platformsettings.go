package platformsettings

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
)

type PlatformSettings struct {
	BaseDomain      string  `json:"base_domain" transform:"lowercase"`
	ACMEEmail       string  `json:"acme_email"`
	CloudflareToken *string `json:"cloudflare_token"`
	RemoveToken     bool    `json:"remove_token"`
	PublicIP        string  `json:"public_ip"`
}

func (f *PlatformSettings) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.BaseDomain, rule.Max(253), rule.Regex(models.HostPattern)),
		rule.Field(&f.ACMEEmail, rule.Email, rule.Max(255)),
		rule.Field(&f.CloudflareToken, rule.Max(200), rule.Regex(`^[A-Za-z0-9_-]+$`)),
		rule.Field(&f.PublicIP, rule.IP),
	)
}

func Show(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManagePlatform(m)); err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{}
	for prop, key := range map[string]string{"baseDomain": models.SettingBaseDomain, "acmeEmail": models.SettingACMEEmail, "token": models.SettingCloudflareToken, "publicIP": models.SettingPublicIP, "detectedIP": models.SettingDetectedIP} {
		value, err := models.Setting(r, key)
		if err != nil {
			return web.Fail(err)
		}
		props[prop] = value
	}
	// The token is write-only: the page only learns whether one is set.
	props["hasCloudflareToken"] = props["token"] != ""
	delete(props, "token")

	latest, err := models.Setting(r, models.SettingLatestVersion)
	if err != nil {
		return web.Fail(err)
	}
	panel := services.From(r)
	props["version"] = actions.Version
	// shortcut: any other tag counts as newer, since releases only move forward; compare semver if downgrades appear.
	props["update"] = actions.PanelRepository(panel.PanelImage) != "" && panel.PanelDir != "" && latest != "" && latest != actions.Version
	props["latestVersion"] = latest

	return inertia.Render("Settings/Show", props)
}

func Update(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManagePlatform(m)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[PlatformSettings]()
	if err != nil {
		return web.Fail(err)
	}

	if err := models.SetSetting(r, models.SettingBaseDomain, form.BaseDomain); err != nil {
		return web.Fail(err)
	}
	if err := models.SetSetting(r, models.SettingACMEEmail, form.ACMEEmail); err != nil {
		return web.Fail(err)
	}
	if err := models.SetSetting(r, models.SettingPublicIP, form.PublicIP); err != nil {
		return web.Fail(err)
	}
	tokenChanged := form.RemoveToken || form.CloudflareToken != nil
	if tokenChanged {
		token := ""
		if !form.RemoveToken {
			token = *form.CloudflareToken
		}
		if err := models.SetSecretSetting(r, models.SettingCloudflareToken, token); err != nil {
			return web.Fail(err)
		}
	}

	err = actions.Audit(r, m.TeamID, "platform.settings_updated", actions.Subject{Type: "settings", ID: "platform"},
		map[string]any{"base_domain": form.BaseDomain, "dns_token_changed": tokenChanged})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Settings saved. Restart the proxy to apply DNS changes, and redeploy services for new certificates.")

	return web.RedirectRoute("settings.show")
}
