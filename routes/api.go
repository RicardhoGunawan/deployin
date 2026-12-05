package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/actions"
	apideployments "app/handlers/api/deployments"
	"app/handlers/api/openapi"
	apiprojects "app/handlers/api/projects"
	apiservices "app/handlers/api/services"
	"app/handlers/apitokens"
	"app/handlers/githubappwebhooks"
	"app/handlers/webhooks"
	"app/models"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)
	route.Post("/webhooks/github-app", githubappwebhooks.Store).Name("github-app-webhooks.store")
	route.Post("/webhooks/{service}", webhooks.Store).Name("webhooks.store")

	route.Get("/v1/openapi.json", openapi.Show).Name("api.openapi")

	route.Middleware(auth.Via(apitokens.User), auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/user", me)

		route.Prefix("/v1").Name("api.").Group(func(route *routing.Router) {
			route.Get("/user", me)
			route.Get("/projects", apiprojects.Index).Name("projects.index")
			route.Get("/services", apiservices.Index).Name("services.index")
			route.Get("/services/{service}", apiservices.Show).Name("services.show")
			route.Post("/services/{service}/deployments", apideployments.Store).Name("services.deployments.store")
			route.Get("/deployments/{deployment}", apideployments.Show).Name("deployments.show")
		})
	})
}

func me(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"user": models.CurrentUser(r), "team": m.Team, "role": m.Role})
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"deployin": actions.Version, "laravel": laravel.Version})
}
