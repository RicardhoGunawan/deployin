package actions

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"uuid"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

var ErrUnknownEngine = errors.New("unknown database engine")

// CreateDatabase adds a database service with generated credentials, stored as secret env vars, and queues its first deployment.
func CreateDatabase(ctx context.Context, environment *models.Environment, serverID *uuid.UUID, name, engineName string, user *models.User, o DatabaseOptions) (*models.Service, error) {
	service, err := newDatabase(ctx, environment, serverID, name, engineName, o)
	if err != nil {
		return nil, err
	}
	if _, err := Deploy(ctx, service, user, "create"); err != nil {
		return nil, err
	}

	return service, nil
}

// DatabaseOptions are what the person chose; anything left empty gets the engine's default or a fresh password.
type DatabaseOptions struct {
	Image, User, Password, Database string
	// AppName keeps a cloned database reachable at the original's hostname.
	AppName     string
	Description *string
}

// newDatabase records a database with fresh credentials and its own volume, without deploying it.
func newDatabase(ctx context.Context, environment *models.Environment, serverID *uuid.UUID, name, engineName string, o DatabaseOptions) (*models.Service, error) {
	engine, ok := models.DatabaseEngines[engineName]
	if !ok {
		return nil, ErrUnknownEngine
	}
	o.Image = cmp.Or(o.Image, engine.Image)
	o.User = cmp.Or(o.User, "app")
	o.Password = cmp.Or(o.Password, rand.Text())
	o.Database = cmp.Or(o.Database, "app")

	secret, err := NewWebhookSecret()
	if err != nil {
		return nil, err
	}

	service := models.Service{
		EnvironmentID:  environment.ID,
		ServerID:       serverID,
		Name:           name,
		SourceType:     models.SourceImage,
		Description:    o.Description,
		Image:          o.Image,
		AppName:        o.AppName,
		InternalPort:   &engine.Port,
		DatabaseEngine: &engineName,
		WebhookSecret:  new(crypt.NewEncrypted(secret)),
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &service); err != nil {
			return err
		}
		if err := model.Update(ctx, &service, db.Values{"volume_name": "paas-data-" + service.ID.String()}); err != nil {
			return err
		}

		for key, value := range engine.Env(o.User, o.Password, o.Database) {
			v := models.EnvVar{ServiceID: service.ID, Key: key, Value: crypt.NewEncrypted(value), IsSecret: true}
			if err := model.Create(ctx, &v); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &service, nil
}

// DatabaseURL is the connection string other services on the proxy network use.
func DatabaseURL(svc *models.Service) string {
	engine, ok := svc.Engine()
	if !ok {
		return ""
	}

	env := map[string]string{}
	for _, v := range svc.EnvVars {
		env[v.Key] = v.Value.Value
	}

	return engine.URL(env, svc.Hostname())
}
