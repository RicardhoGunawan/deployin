package actions

import (
	"context"
	"errors"
	"net/url"
	"time"
	"uuid"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/gitprovider"
	"app/models"
)

var ErrRepoNotOnProvider = errors.New("the repository must be on the chosen git provider")

func GitClient(p *models.GitProvider) gitprovider.Client {
	return gitprovider.Client{Type: string(p.Type), APIURL: p.APIURL, Token: p.Token.Value, Installation: p.AppID != nil}
}

// OAuthApp is the platform's registered OAuth app for the provider type; ok is false when none is configured.
func OAuthApp(ctx context.Context, kind string) (app gitprovider.OAuthApp, ok bool, err error) {
	keys := map[string][3]string{
		gitprovider.GitHub: {"", models.SettingGitHubClientID, models.SettingGitHubClientSecret},
		gitprovider.GitLab: {models.SettingGitLabURL, models.SettingGitLabClientID, models.SettingGitLabClientSecret},
	}[kind]
	app = gitprovider.OAuthApp{Type: kind, BaseURL: gitprovider.GitHubURL}
	if kind == gitprovider.GitLab {
		if app.BaseURL, err = models.Setting(ctx, keys[0]); err != nil {
			return app, false, err
		}
		if app.BaseURL == "" {
			app.BaseURL = "https://gitlab.com"
		}
	}
	if app.ClientID, err = models.Setting(ctx, keys[1]); err != nil {
		return app, false, err
	}
	if app.ClientSecret, err = models.SecretSetting(ctx, keys[2]); err != nil {
		return app, false, err
	}

	return app, app.ClientID != "" && app.ClientSecret != "", nil
}

// ProviderClient is GitClient with an OAuth token refreshed first when it's about to expire. The row lock keeps two
// requests from spending the same single-use refresh token.
func ProviderClient(ctx context.Context, p *models.GitProvider) (gitprovider.Client, error) {
	if p.AppID != nil && p.InstallationID == nil {
		return gitprovider.Client{}, errors.New("the GitHub App isn't installed yet; install it in Settings → Git")
	}
	if (p.RefreshToken == nil && p.AppID == nil) || (p.TokenExpiresAt != nil && time.Until(*p.TokenExpiresAt) > 2*time.Minute) {
		return GitClient(p), nil
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		fresh, err := model.Query[models.GitProvider]().WhereEq("id", p.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if fresh.TokenExpiresAt != nil && time.Until(*fresh.TokenExpiresAt) > 2*time.Minute {
			*p = fresh
			return nil
		}
		if fresh.AppID != nil {
			token, expires, err := gitprovider.App{ID: *fresh.AppID, PrivateKey: fresh.PrivateKey.Value}.InstallationToken(ctx, *fresh.InstallationID)
			if err != nil {
				return err
			}
			return model.Update(ctx, p, db.Values{"token": crypt.NewEncrypted(token), "token_expires_at": expires})
		}
		app, ok, err := OAuthApp(ctx, string(p.Type))
		if err != nil || !ok {
			return errors.New("the OAuth app is no longer configured; reconnect the provider")
		}
		redirect, err := urls.Route(ctx, "git-oauth.callback", "type", string(p.Type))
		if err != nil {
			return err
		}
		token, err := app.Refresh(ctx, fresh.RefreshToken.Value, redirect)
		if err != nil {
			return err
		}
		expires := time.Now().Add(time.Duration(token.ExpiresIn) * time.Second)
		return model.Update(ctx, p, db.Values{
			"token":            crypt.NewEncrypted(token.AccessToken),
			"refresh_token":    new(crypt.NewEncrypted(token.RefreshToken)),
			"token_expires_at": expires,
		})
	})
	if err != nil {
		return gitprovider.Client{}, err
	}

	return GitClient(p), nil
}

// CheckGitProvider makes sure the provider is the team's and the repository lives on its host, so a provider's
// token is never sent to another server.
func CheckGitProvider(ctx context.Context, teamID int64, providerID uuid.UUID, repoURL string) error {
	provider, err := models.TeamGitProviders(teamID).WhereEq("id", providerID).First(ctx)
	if err != nil {
		return ErrRepoNotOnProvider
	}
	u, err := url.Parse(repoURL)
	if err != nil || u.Scheme != "https" || u.Host != GitClient(&provider).CloneHost() {
		return ErrRepoNotOnProvider
	}

	return nil
}

// gitToken is the token a build clones with: the provider's when the service uses one, else its own.
func gitToken(ctx context.Context, svc *models.Service) (string, error) {
	if svc.GitProviderID != nil {
		provider, err := model.Find[models.GitProvider](ctx, *svc.GitProviderID)
		if err != nil {
			return "", err
		}
		client, err := ProviderClient(ctx, &provider)
		return client.Token, err
	}
	if svc.GitToken != nil {
		return svc.GitToken.Value, nil
	}

	return "", nil
}

// RegisterWebhook adds the service's webhook to its repository on the provider, so pushes deploy it. The service is
// already saved: a failure only means the user adds the webhook by hand, so it's returned for a warning.
func RegisterWebhook(ctx context.Context, svc *models.Service) error {
	if svc.GitProviderID == nil || svc.GitRepoURL == nil || svc.WebhookSecret == nil {
		return nil
	}
	provider, err := model.Find[models.GitProvider](ctx, *svc.GitProviderID)
	if err != nil {
		return err
	}
	// A GitHub App already sends every push of the repositories it was granted to its own webhook.
	if provider.AppID != nil {
		return nil
	}
	target, err := urls.Route(ctx, "webhooks.store", "service", svc.ID)
	if err != nil {
		return err
	}
	client, err := ProviderClient(ctx, &provider)
	if err != nil {
		return err
	}
	id, err := client.CreateHook(ctx, gitprovider.RepoFromURL(*svc.GitRepoURL), target, svc.WebhookSecret.Value)
	if err != nil {
		return err
	}

	return model.Update(ctx, svc, db.Values{"git_hook_id": id})
}

// UnregisterWebhook removes the webhook RegisterWebhook added; a hook already gone on the provider is fine.
func UnregisterWebhook(ctx context.Context, svc *models.Service) {
	if svc.GitProviderID == nil || svc.GitHookID == nil || svc.GitRepoURL == nil {
		return
	}
	provider, err := model.Find[models.GitProvider](ctx, *svc.GitProviderID)
	if err != nil {
		return
	}
	client, err := ProviderClient(ctx, &provider)
	if err != nil {
		return
	}
	_ = client.DeleteHook(ctx, gitprovider.RepoFromURL(*svc.GitRepoURL), *svc.GitHookID)
}
