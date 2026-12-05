package actions

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// CloneEnvironment copies an environment's services, their variables and scheduled tasks, and its shared variables
// into a new environment of the same project. Databases get fresh credentials and empty volumes, domains aren't
// copied (each host routes to one service), and nothing is deployed until asked.
func CloneEnvironment(ctx context.Context, source *models.Environment, name string) (*models.Environment, error) {
	services, err := model.Query[models.Service]().With("env_vars").
		WhereEq("environment_id", source.ID).WhereNull("preview_of").OrderBy("created_at").Get(ctx)
	if err != nil {
		return nil, err
	}
	shared, err := model.Query[models.SharedEnvVar]().WhereEq("environment_id", source.ID).Get(ctx)
	if err != nil {
		return nil, err
	}
	tasks, err := model.Query[models.ScheduledTask]().WhereRelationEq("service", "environment_id", source.ID).Get(ctx)
	if err != nil {
		return nil, err
	}

	clone := models.Environment{ProjectID: source.ProjectID, Name: name}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &clone); err != nil {
			return err
		}
		for _, v := range shared {
			copied := models.SharedEnvVar{EnvironmentID: clone.ID, Key: v.Key, Value: crypt.NewEncrypted(v.Value.Value), IsSecret: v.IsSecret}
			if err := model.Create(ctx, &copied); err != nil {
				return err
			}
		}

		for _, svc := range services {
			copied, err := cloneService(ctx, &clone, &svc)
			if err != nil {
				return fmt.Errorf("copying %s: %w", svc.Name, err)
			}
			for _, task := range tasks {
				if task.ServiceID != svc.ID {
					continue
				}
				task.ID, task.ServiceID, task.LastRunAt = 0, copied.ID, nil
				if err := model.Create(ctx, &task); err != nil {
					return err
				}
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &clone, nil
}

func cloneService(ctx context.Context, environment *models.Environment, svc *models.Service) (*models.Service, error) {
	if svc.DatabaseEngine != nil {
		return newDatabase(ctx, environment, svc.ServerID, svc.Name, *svc.DatabaseEngine, DatabaseOptions{Image: svc.Image, Description: svc.Description, AppName: svc.AppName})
	}

	secret, err := NewWebhookSecret()
	if err != nil {
		return nil, err
	}
	copied := *svc
	copied.ID = [16]byte{}
	copied.EnvironmentID = environment.ID
	copied.Status, copied.ContainerName, copied.NeedsRedeploy = models.ServiceCreated, nil, false
	copied.WebhookSecret = new(crypt.NewEncrypted(secret))
	copied.PreviewOf, copied.PRNumber, copied.GitHookID = nil, nil, nil
	copied.Domains, copied.EnvVars, copied.Environment, copied.Server = nil, nil, nil, nil
	if err := model.Create(ctx, &copied); err != nil {
		return nil, err
	}

	for _, v := range svc.EnvVars {
		row := models.EnvVar{ServiceID: copied.ID, Key: v.Key, Value: crypt.NewEncrypted(v.Value.Value), IsSecret: v.IsSecret, IsBuildTime: v.IsBuildTime}
		if err := model.Create(ctx, &row); err != nil {
			return nil, err
		}
	}

	return &copied, nil
}

// DeployEnvironment queues a deployment of every service of the environment, skipping those already deploying.
// Databases go first, so an application's pre-deploy migrations find them sooner.
func DeployEnvironment(ctx context.Context, environment *models.Environment, user *models.User) (int, error) {
	services, err := model.Query[models.Service]().WhereEq("environment_id", environment.ID).WhereNull("preview_of").Get(ctx)
	if err != nil {
		return 0, err
	}

	queued := 0
	var errs []error
	for _, first := range []bool{true, false} {
		for _, svc := range services {
			if (svc.DatabaseEngine != nil) != first {
				continue
			}
			_, err := Deploy(ctx, &svc, user, "manual")
			switch {
			case errors.Is(err, ErrDeploymentInProgress):
			case err != nil:
				errs = append(errs, fmt.Errorf("%s: %w", svc.Name, err))
			default:
				queued++
			}
		}
	}

	return queued, errors.Join(errs...)
}
