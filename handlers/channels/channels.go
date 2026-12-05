package channels

import (
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type NewChannel struct {
	Type     string `json:"type"`
	Name     string `json:"name"`
	BotToken string `json:"bot_token"`
	ChatID   string `json:"chat_id"`
	URL      string `json:"url"`
	Email    string `json:"email"`
}

func (f *NewChannel) Rules() validation.Rules {
	telegram := f.Type == string(models.ChannelTelegram)
	needsURL := f.Type == string(models.ChannelDiscord) || f.Type == string(models.ChannelSlack) || f.Type == string(models.ChannelWebhook)

	return validation.For(f,
		rule.Field(&f.Type, rule.Required, rule.In(models.ChannelTypes...)),
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.BotToken, rule.When(telegram, rule.Required), rule.Max(255), rule.Regex(`^[A-Za-z0-9:_-]*$`)),
		rule.Field(&f.ChatID, rule.When(telegram, rule.Required), rule.Max(100)),
		rule.Field(&f.URL, rule.When(needsURL, rule.Required), rule.Max(1000), rule.URLSchemes("https")),
		rule.Field(&f.Email, rule.When(f.Type == string(models.ChannelEmail), rule.Required), rule.Email),
	)
}

func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[NewChannel]()
	if err != nil {
		return web.Fail(err)
	}

	channel := models.NotificationChannel{
		TeamID: m.TeamID,
		Type:   models.ChannelType(form.Type),
		Name:   form.Name,
		Config: crypt.NewEncrypted(models.ChannelConfig{BotToken: form.BotToken, ChatID: form.ChatID, URL: form.URL, Email: form.Email}),
	}
	if err := model.Create(r, &channel); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "channel.created", actions.Subject{Type: "notification_channel", ID: strconv.FormatInt(channel.ID, 10)}, map[string]any{"type": form.Type}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("notifications.index")
}

func Destroy(r *web.Request) *web.Response {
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

	if err := model.Delete(r, &channel); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "channel.deleted", actions.Subject{Type: "notification_channel", ID: strconv.FormatInt(channel.ID, 10)}, nil); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("notifications.index")
}
