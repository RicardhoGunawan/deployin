package actions

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/models"
)

// Template is a one-click app: a compose file, the secrets to generate for it, and the service and port that get a domain.
type Template struct {
	Slug        string            `json:"slug"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Compose     string            `json:"-"`
	Secrets     []string          `json:"-"`
	Env         map[string]string `json:"-"`
	Service     string            `json:"-"`
	Port        int64             `json:"-"`
}

var Templates = []Template{
	{
		Slug: "uptime-kuma", Name: "Uptime Kuma", Description: "Self-hosted uptime monitoring", Service: "uptime-kuma", Port: 3001,
		Compose: `services:
  uptime-kuma:
    image: louislam/uptime-kuma:1
    restart: unless-stopped
    volumes:
      - data:/app/data
volumes:
  data:
`,
	},
	{
		Slug: "wordpress", Name: "WordPress", Description: "WordPress with MariaDB", Service: "wordpress", Port: 80,
		Secrets: []string{"DB_PASSWORD", "DB_ROOT_PASSWORD"},
		Compose: `services:
  wordpress:
    image: wordpress:6-apache
    restart: unless-stopped
    depends_on: [db]
    environment:
      WORDPRESS_DB_HOST: db
      WORDPRESS_DB_USER: wordpress
      WORDPRESS_DB_PASSWORD: ${DB_PASSWORD}
      WORDPRESS_DB_NAME: wordpress
    volumes:
      - wordpress:/var/www/html
  db:
    image: mariadb:11.4
    restart: unless-stopped
    environment:
      MARIADB_DATABASE: wordpress
      MARIADB_USER: wordpress
      MARIADB_PASSWORD: ${DB_PASSWORD}
      MARIADB_ROOT_PASSWORD: ${DB_ROOT_PASSWORD}
    volumes:
      - db:/var/lib/mysql
volumes:
  wordpress:
  db:
`,
	},
	{
		Slug: "gitea", Name: "Gitea", Description: "Lightweight Git hosting", Service: "gitea", Port: 3000,
		Compose: `services:
  gitea:
    image: gitea/gitea:1.22
    restart: unless-stopped
    environment:
      USER_UID: "1000"
      USER_GID: "1000"
    volumes:
      - data:/data
volumes:
  data:
`,
	},
	{
		Slug: "n8n", Name: "n8n", Description: "Workflow automation", Service: "n8n", Port: 5678,
		Secrets: []string{"N8N_ENCRYPTION_KEY"},
		Compose: `services:
  n8n:
    image: n8nio/n8n:latest
    restart: unless-stopped
    environment:
      N8N_ENCRYPTION_KEY: ${N8N_ENCRYPTION_KEY}
    volumes:
      - data:/home/node/.n8n
volumes:
  data:
`,
	},
	{
		Slug: "vaultwarden", Name: "Vaultwarden", Description: "Bitwarden-compatible password manager (needs HTTPS)", Service: "vaultwarden", Port: 80,
		Env: map[string]string{"SIGNUPS_ALLOWED": "true"},
		Compose: `services:
  vaultwarden:
    image: vaultwarden/server:latest
    restart: unless-stopped
    environment:
      SIGNUPS_ALLOWED: ${SIGNUPS_ALLOWED}
    volumes:
      - data:/data
volumes:
  data:
`,
	},
}

var ErrUnknownTemplate = errors.New("unknown template")

func FindTemplate(slug string) (Template, bool) {
	for _, t := range Templates {
		if t.Slug == slug {
			return t, true
		}
	}

	return Template{}, false
}

// CreateFromTemplate adds the template as a compose service with generated secrets, a domain under the base domain
// when one is set, and queues its first deployment.
func CreateFromTemplate(ctx context.Context, environment *models.Environment, serverID *uuid.UUID, name, slug string, user *models.User) (*models.Service, error) {
	template, ok := FindTemplate(slug)
	if !ok {
		return nil, ErrUnknownTemplate
	}

	secret, err := NewWebhookSecret()
	if err != nil {
		return nil, err
	}
	service := models.Service{
		EnvironmentID: environment.ID,
		ServerID:      serverID,
		Name:          name,
		SourceType:    models.SourceCompose,
		ComposeFile:   &template.Compose,
		WebhookSecret: new(crypt.NewEncrypted(secret)),
	}

	baseDomain, err := models.Setting(ctx, models.SettingBaseDomain)
	if err != nil {
		return nil, err
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &service); err != nil {
			return err
		}

		for _, key := range template.Secrets {
			v := models.EnvVar{ServiceID: service.ID, Key: key, Value: crypt.NewEncrypted(strings.ToLower(rand.Text())), IsSecret: true}
			if err := model.Create(ctx, &v); err != nil {
				return err
			}
		}
		for key, value := range template.Env {
			v := models.EnvVar{ServiceID: service.ID, Key: key, Value: crypt.NewEncrypted(value)}
			if err := model.Create(ctx, &v); err != nil {
				return err
			}
		}

		if baseDomain == "" {
			return nil
		}
		domain := models.Domain{
			ServiceID: service.ID, Host: service.Slug() + "." + baseDomain, PathPrefix: "/", HTTPSEnabled: true,
			Port: &template.Port, ComposeService: &template.Service,
		}

		return model.Create(ctx, &domain)
	})
	if err != nil {
		return nil, err
	}

	if _, err := Deploy(ctx, &service, user, "create"); err != nil {
		return nil, err
	}

	return &service, nil
}
