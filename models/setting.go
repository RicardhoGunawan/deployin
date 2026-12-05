package models

import (
	"context"
	"errors"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

const (
	SettingBaseDomain = "base_domain"
	SettingACMEEmail  = "acme_email"
	// SettingCloudflareToken is stored encrypted; with it, the local proxy issues *.base_domain certificates over DNS.
	SettingCloudflareToken = "cloudflare_dns_token"
	// SettingPublicIP is this server's address, which domains on it must point to.
	SettingPublicIP = "public_ip"
	// SettingDetectedIP is the address this server reaches the internet from, found by DetectPublicIP; SettingPublicIP overrides it.
	SettingDetectedIP = "detected_public_ip"
	// SettingLatestVersion is the newest released panel version, found by CheckPanelUpdate.
	SettingLatestVersion = "latest_panel_version"
)

// SecretSetting decrypts a setting stored with SetSecretSetting.
func SecretSetting(ctx context.Context, key string) (string, error) {
	value, err := Setting(ctx, key)
	if err != nil || value == "" {
		return "", err
	}

	return crypt.DecryptString(ctx, value)
}

func SetSecretSetting(ctx context.Context, key, value string) error {
	if value == "" {
		return SetSetting(ctx, key, "")
	}
	encrypted, err := crypt.EncryptString(ctx, value)
	if err != nil {
		return err
	}

	return SetSetting(ctx, key, encrypted)
}

func Setting(ctx context.Context, key string) (string, error) {
	value, err := db.Table("settings").WhereEq("key", key).Value[string](ctx, "value")
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return "", nil
	}

	return value, err
}

func SetSetting(ctx context.Context, key, value string) error {
	now := date.Now(ctx)
	_, err := db.Table("settings").Upsert(ctx,
		[]db.Values{{"key": key, "value": value, "created_at": now, "updated_at": now}},
		[]string{"key"},
		[]string{"value", "updated_at"},
	)

	return err
}

// HostPattern accepts lowercase DNS names only, which also keeps backticks out of Traefik rules...
const HostPattern = `(?i)^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`

// OAuth apps the platform owner registered with GitHub and GitLab; the secrets go through SetSecretSetting.
const (
	SettingGitHubClientID     = "github_oauth_client_id"
	SettingGitHubClientSecret = "github_oauth_client_secret"
	SettingGitLabURL          = "gitlab_oauth_url"
	SettingGitLabClientID     = "gitlab_oauth_client_id"
	SettingGitLabClientSecret = "gitlab_oauth_client_secret"
)
