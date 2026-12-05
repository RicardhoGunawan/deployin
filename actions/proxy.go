package actions

import (
	"context"
	"time"

	"go.laravel.com/queue"

	"app/models"
	"app/services"
)

// StartProxy (re)starts this server's Traefik with the platform's Let's Encrypt email (optional) and Cloudflare token.
func StartProxy(ctx context.Context) error {
	email, err := models.Setting(ctx, models.SettingACMEEmail)
	if err != nil {
		return err
	}
	token, err := models.SecretSetting(ctx, models.SettingCloudflareToken)
	if err != nil {
		return err
	}

	return services.From(ctx).Docker.InstallProxy(ctx, email, token)
}

// InstallProxy starts the proxy in the background once setup finishes, so domains work without a manual step.
type InstallProxy struct{}

func (InstallProxy) JobName() string { return "proxy.install" }

func (InstallProxy) JobOptions() queue.Options {
	return queue.Options{Timeout: 10 * time.Minute}
}

func (InstallProxy) Handle(ctx context.Context) error { return StartProxy(ctx) }
