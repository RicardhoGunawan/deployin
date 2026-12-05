package bootstrap

import (
	"errors"
	"os"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/middleware"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// Behind the bundled Traefik, the panel sees its Docker network's address; trust only what's configured.
			if proxies := os.Getenv("PAAS_TRUSTED_PROXIES"); proxies != "" {
				m.Proxies = strings.Split(proxies, ",")
			}
			m.Global.Append(middleware.SecurityHeaders{})

			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
				// Browsers offer Web Crypto only over HTTPS, so a panel at http://<ip>:3000 can't encrypt history.
				EncryptHistory: strings.HasPrefix(cfg.App.URL, "https://"),
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),
	}
}

func share(r *web.Request) (inertia.Props, error) {
	props := inertia.Props{
		"name":      config.From(r).App.Name,
		"status":    r.Session().Get("status"),
		"auth.user": models.CurrentUser(r),
	}

	if auth.Check(r) {
		membership, err := models.CurrentMembership(r)
		if _, none := errors.AsType[*db.NotFoundError](err); none {
			return props, nil
		}
		if err != nil {
			return nil, err
		}
		props["auth.team"] = membership.Team
		props["auth.role"] = membership.Role

		teams, err := model.Query[models.Team]().
			WhereRelationEq("memberships", "user_id", membership.UserID).
			OrderBy("name").
			Select("id", "name").
			Get[struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		}](r)
		if err != nil {
			return nil, err
		}
		props["auth.teams"] = teams
		platform, err := auth.Can(r, models.ManagePlatform(membership))
		if err != nil {
			return nil, err
		}
		props["auth.platform"] = platform
	}

	return props, nil
}
