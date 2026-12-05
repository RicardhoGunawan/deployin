package channeltests

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Store sends a test message through the channel.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}

	channel, err := models.TeamChannels(m.TeamID).FromRoute(r, "notification_channel")
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.Notify(r, &channel, "Test notification", "Notifications from this channel work."); err != nil {
		return web.Invalid("channel", "Sending failed: "+err.Error())
	}

	inertia.Flash(r, "toast", "Test notification sent.")

	return web.RedirectRoute("notifications.index")
}
