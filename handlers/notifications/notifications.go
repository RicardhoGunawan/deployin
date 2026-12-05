package notifications

import (
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// Index shows the team's channels, alert rules and recent alerts.
func Index(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	channels, err := models.TeamChannels(m.TeamID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	rules, err := models.TeamAlertRules(m.TeamID).With("service").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	alerts, err := model.Query[models.Alert]().
		With("rule").
		WhereRelationEq("rule", "team_id", m.TeamID).
		Latest("fired_at").
		Limit(50).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	services, err := models.TeamServices(m.TeamID).Select("id", "name").OrderBy("name").Get[struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}](r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Notifications/Index", inertia.Props{
		"channels":     channels,
		"rules":        rules,
		"alerts":       alerts,
		"services":     services,
		"channelTypes": models.ChannelTypes,
		"metrics":      models.AlertMetrics,
		"emailReady":   config.From(r).Mail.Mailer != "log",
	})
}
