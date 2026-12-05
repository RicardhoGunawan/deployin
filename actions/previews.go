package actions

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

const MaxPreviews = 10

var (
	ErrTooManyPreviews = errors.New("this service already has the maximum number of previews")
	ErrInvalidBranch   = errors.New("the pull request's branch name isn't allowed")
	branchPattern      = regexp.MustCompile(models.BranchPattern)
)

// DeployPreview creates (or updates) the pull request's preview service, a copy of svc that builds the PR's branch,
// and queues its deployment.
func DeployPreview(ctx context.Context, svc *models.Service, number int64, branch string) (*models.Service, error) {
	if !branchPattern.MatchString(branch) || len(branch) > 255 {
		return nil, ErrInvalidBranch
	}

	preview, err := model.Query[models.Service]().WhereEq("preview_of", svc.ID).WhereEq("pr_number", number).First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		created, err := createPreview(ctx, svc, number, branch)
		if err != nil {
			return nil, err
		}
		preview = *created
	} else if err != nil {
		return nil, err
	} else if err := model.Update(ctx, &preview, db.Values{"git_branch": branch}); err != nil {
		return nil, err
	}

	if _, err := Deploy(ctx, &preview, nil, "preview"); err != nil && !errors.Is(err, ErrDeploymentInProgress) {
		return nil, err
	}

	return &preview, nil
}

func createPreview(ctx context.Context, svc *models.Service, number int64, branch string) (*models.Service, error) {
	count, err := model.Query[models.Service]().WhereEq("preview_of", svc.ID).Count(ctx)
	if err != nil {
		return nil, err
	}
	if count >= MaxPreviews {
		return nil, ErrTooManyPreviews
	}

	envVars, err := model.Query[models.EnvVar]().WhereEq("service_id", svc.ID).Get(ctx)
	if err != nil {
		return nil, err
	}
	baseDomain, err := models.Setting(ctx, models.SettingBaseDomain)
	if err != nil {
		return nil, err
	}

	preview := *svc
	preview.ID = [16]byte{}
	preview.Name = fmt.Sprintf("%s-pr-%d", svc.Name, number)
	preview.AppName = fmt.Sprintf("%s-pr-%d", svc.TechnicalName(), number)
	preview.GitBranch = &branch
	preview.PreviewOf, preview.PRNumber = &svc.ID, &number
	preview.PreviewsEnabled, preview.AutoDeploy = false, false
	preview.Status, preview.ContainerName, preview.NeedsRedeploy = models.ServiceCreated, nil, false
	preview.WebhookSecret, preview.GitHookID = nil, nil
	preview.Domains, preview.EnvVars, preview.Environment, preview.Server = nil, nil, nil, nil

	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &preview); err != nil {
			return err
		}
		for _, v := range envVars {
			copied := models.EnvVar{ServiceID: preview.ID, Key: v.Key, Value: crypt.NewEncrypted(v.Value.Value), IsSecret: v.IsSecret, IsBuildTime: v.IsBuildTime}
			if err := model.Create(ctx, &copied); err != nil {
				return err
			}
		}
		if baseDomain == "" || svc.InternalPort == nil {
			return nil
		}
		domain := models.Domain{ServiceID: preview.ID, Host: preview.Slug() + "." + baseDomain, PathPrefix: "/", HTTPSEnabled: true}

		return model.Create(ctx, &domain)
	})
	if err != nil {
		return nil, err
	}

	return &preview, nil
}

// RemovePreview tears down the pull request's preview, if there is one.
func RemovePreview(ctx context.Context, svc *models.Service, number int64) error {
	preview, err := model.Query[models.Service]().WhereEq("preview_of", svc.ID).WhereEq("pr_number", number).First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil
	}
	if err != nil {
		return err
	}

	return DeleteService(ctx, &preview, false)
}
