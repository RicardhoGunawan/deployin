package actions

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/httpclient"

	"app/models"
	"app/services"
)

// Version is the running panel's release, set at build time with -ldflags "-X app/actions.Version=v1.2.3".
var Version = "dev"

// PanelRepository is the GitHub repository the panel's image is published from, or "" for an image built locally.
func PanelRepository(image string) string {
	repo, ok := strings.CutPrefix(image, "ghcr.io/")
	if !ok {
		return ""
	}
	repo, _, _ = strings.Cut(repo, ":")

	return repo
}

// CheckPanelUpdate stores the newest released version, so Web Server can offer the update.
func CheckPanelUpdate(ctx context.Context) error {
	repo := PanelRepository(services.From(ctx).PanelImage)
	if repo == "" {
		return nil
	}
	res, err := httpclient.Timeout(10*time.Second).AcceptJSON().Get(ctx, "https://api.github.com/repos/"+repo+"/releases/latest")
	if err != nil || !res.Successful() {
		return err
	}
	release, err := res.JSON[struct {
		Tag string `json:"tag_name"`
	}]()
	if err != nil || release.Tag == "" {
		return err
	}

	return models.SetSetting(ctx, models.SettingLatestVersion, release.Tag)
}
