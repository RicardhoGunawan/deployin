package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

// emailChannel stands for one added before only Telegram was offered.
func emailChannel(t *testing.T, client *laraveltest.Client, owner models.Membership) models.NotificationChannel {
	t.Helper()
	channel(t, client, owner.TeamID, models.ChannelEmail, models.ChannelConfig{Email: "ops@example.com"})
	found, err := models.TeamChannels(owner.TeamID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return found
}

func TestOnlyTelegramChannelsCanBeAdded(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.Membership)

	client.ActingAs(owner.User).Get("/notifications").AssertProp("channelTypes", []string{"telegram"})
	for _, kind := range []string{"email", "discord", "slack", "webhook"} {
		client.ActingAs(owner.User).Post("/notification-channels", url.Values{"type": {kind}, "name": {"Ops"}, "email": {"ops@example.com"}, "url": {"https://hooks.example/x"}}).
			AssertInvalid("type")
	}
	client.ActingAs(owner.User).Post("/notification-channels", url.Values{"type": {"telegram"}, "name": {"Ops"}, "bot_token": {"123:abc"}, "chat_id": {"42"}}).
		AssertRedirect("/notifications")
}

func TestAnEmailTestFailsLoudlyWhileNoMailerIsSetUp(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.Membership)
	sent := mailtest.New(client)
	channel := emailChannel(t, client, owner)

	client.ActingAs(owner.User).Get("/notifications").AssertProp("emailReady", false)
	client.ActingAs(owner.User).Post("/notification-channels/"+strconv.FormatInt(channel.ID, 10)+"/test", nil).AssertInvalid("channel")
	sent.AssertNothingSent()
}

func TestAnEmailTestIsSentThroughTheConfiguredMailer(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"MAIL_MAILER": "resend", "RESEND_API_KEY": "re_test"}))
	owner := client.Create(factories.Membership)
	sent := mailtest.New(client)
	channel := emailChannel(t, client, owner)

	client.ActingAs(owner.User).Get("/notifications").AssertProp("emailReady", true)
	client.ActingAs(owner.User).Post("/notification-channels/"+strconv.FormatInt(channel.ID, 10)+"/test", nil).AssertRedirect("/notifications")
	sent.AssertSent(func(_ mail.Message, email *mail.Email) bool { return true })
}
