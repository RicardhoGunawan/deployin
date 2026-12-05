package models

import (
	"time"
	"uuid"

	"go.laravel.com/crypt"
	"go.laravel.com/model"
)

type GitProviderType string

const (
	GitHub GitProviderType = "github"
	GitLab GitProviderType = "gitlab"
)

// GitProvider is a team's connection to GitHub or GitLab through an access token, used to list repositories and
// to clone them for any service that picks it.
type GitProvider struct {
	ID       uuid.UUID               `json:"id"`
	TeamID   int64                   `json:"team_id"`
	Type     GitProviderType         `json:"type"`
	Name     string                  `json:"name"`
	APIURL   string                  `json:"api_url" db:"api_url"`
	Username string                  `json:"username"`
	Token    crypt.Encrypted[string] `json:"-"`
	// RefreshToken and TokenExpiresAt are set for GitLab OAuth connections, whose access tokens expire.
	RefreshToken   *crypt.Encrypted[string] `json:"-"`
	TokenExpiresAt *time.Time               `json:"token_expires_at"`
	// A GitHub App connection keeps the app's key instead of a user token and mints short-lived installation
	// tokens from it; InstallationID is set once the app is installed on an account.
	AppID          *int64                   `json:"app_id"`
	AppSlug        *string                  `json:"app_slug"`
	PrivateKey     *crypt.Encrypted[string] `json:"-"`
	WebhookSecret  *crypt.Encrypted[string] `json:"-"`
	InstallationID *int64                   `json:"installation_id"`
	CreatedAt      time.Time                `json:"created_at"`
	UpdatedAt      time.Time                `json:"updated_at"`
}

func TeamGitProviders(teamID int64) *model.Builder[GitProvider] {
	return model.Query[GitProvider]().WhereEq("team_id", teamID)
}
