package actions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"

	appconfig "go.laravel.com/config"
	"go.laravel.com/httpclient"
	"go.laravel.com/mail"

	"app/models"
)

// Notify sends one message through a channel.
func Notify(ctx context.Context, channel *models.NotificationChannel, subject, text string) error {
	config := channel.Config.Value

	var res *httpclient.Response
	var err error
	switch channel.Type {
	case models.ChannelTelegram:
		res, err = httpclient.JSON(map[string]string{"chat_id": config.ChatID, "text": subject + "\n" + text}).
			Post(ctx, "https://api.telegram.org/bot"+url.PathEscape(config.BotToken)+"/sendMessage")
	case models.ChannelDiscord:
		res, err = httpclient.JSON(map[string]string{"content": "**" + subject + "**\n" + text}).Post(ctx, config.URL)
	case models.ChannelSlack:
		res, err = httpclient.JSON(map[string]string{"text": "*" + subject + "*\n" + text}).Post(ctx, config.URL)
	case models.ChannelWebhook:
		res, err = httpclient.JSON(map[string]string{"subject": subject, "text": text}).Post(ctx, config.URL)
	case models.ChannelEmail:
		// The default "log" mailer only writes the email to the log, so a test would look sent when nothing was.
		if appconfig.From(ctx).Mail.Mailer == "log" {
			return errors.New("email isn't set up on this server: add MAIL_MAILER and the provider's API key to deploy/.env (see the README)")
		}
		return mail.To(mail.Addr(config.Email)).Send(ctx, mail.Message{Subject: subject, Text: text})
	default:
		return fmt.Errorf("unknown channel type %q", channel.Type)
	}
	if err != nil {
		return err
	}

	return res.EnsureSuccessful()
}

// NotifyTeam sends to every enabled channel of the team; one failing channel doesn't stop the others.
func NotifyTeam(ctx context.Context, teamID int64, subject, text string) error {
	channels, err := models.TeamChannels(teamID).WhereEq("enabled", true).Get(ctx)
	if err != nil {
		return err
	}

	var errs []error
	for _, channel := range channels {
		if err := Notify(ctx, &channel, subject, text); err != nil {
			slog.WarnContext(ctx, "notification failed", "channel", channel.ID, "error", err)
			errs = append(errs, fmt.Errorf("%s: %w", channel.Name, err))
		}
	}

	return errors.Join(errs...)
}
