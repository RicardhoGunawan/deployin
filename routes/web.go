package routes

import (
	"time"

	"app/handlers/account"
	"app/handlers/apitokens"
	"app/handlers/auditlogs"
	"app/handlers/backupdestinations"
	"app/handlers/backuppolicies"
	"app/handlers/backuprestores"
	"app/handlers/backups"
	"app/handlers/currentteam"
	"app/handlers/databases"
	"app/handlers/devices"
	"app/handlers/devicesessions"
	"app/handlers/domaindns"
	"app/handlers/environmentclones"
	"app/handlers/environmentdeployments"
	"app/handlers/generateddomains"
	"app/handlers/githubappinstallations"
	"app/handlers/githubapps"
	"app/handlers/gitoauth"
	"app/handlers/gitoauthapps"
	"app/handlers/gitproviderbranches"
	"app/handlers/gitproviderrepos"
	"app/handlers/gitproviders"
	"app/handlers/invitations"
	"app/handlers/members"
	"app/handlers/monitoring"
	"app/handlers/overview"
	"app/handlers/panelupdates"
	"app/handlers/passwords"
	"app/handlers/platformbackups"
	"app/handlers/platformsettings"
	"app/handlers/proxies"
	"app/handlers/scheduledtaskruns"
	"app/handlers/scheduledtasks"
	"app/handlers/schedules"
	"app/handlers/serverbootstraps"
	"app/handlers/serverhostkeys"
	"app/handlers/servers"
	"app/handlers/servervalidations"
	"app/handlers/servicebackups"
	"app/handlers/servicebasicauths"
	"app/handlers/servicedetails"
	"app/handlers/servicedrops"
	"app/handlers/servicepatches"
	"app/handlers/serviceredirects"
	"app/handlers/servicesources"
	"app/handlers/servicevolumes"
	"app/handlers/sharedenvvars"
	"app/handlers/teams"
	"app/handlers/templates"
	"app/handlers/terminals"
	"app/handlers/terminalsessions"
	"app/handlers/twofactor"
	"app/handlers/twofactorchallenge"
	"app/handlers/volumebackupruns"
	"app/handlers/volumebackups"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/alertrules"
	"app/handlers/channels"
	"app/handlers/channeltests"
	"app/handlers/dashboard"
	"app/handlers/deploymentcancellations"
	"app/handlers/deploymentlogs"
	"app/handlers/deployments"
	"app/handlers/domains"
	"app/handlers/environments"
	"app/handlers/envvars"
	"app/handlers/notifications"
	"app/handlers/projects"
	"app/handlers/rollbacks"
	"app/handlers/runningservices"
	"app/handlers/servermetrics"
	"app/handlers/servicelogs"
	"app/handlers/servicemetrics"
	"app/handlers/servicerestarts"
	"app/handlers/services"
	"app/handlers/servicestats"
	"app/handlers/sessions"
	"app/handlers/setup"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/setup", setup.Create).Name("setup.create")
		route.Post("/setup", setup.Store).Name("setup.store")
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store).Name("login.store")
		route.Get("/two-factor-challenge", twofactorchallenge.Create).Name("two-factor.challenge")
		route.Post("/two-factor-challenge", twofactorchallenge.Store).Name("two-factor.challenge.store")
	})

	route.Get("/invitations/{token}", invitations.Show).Name("invitations.show")
	route.Post("/invitations/{token}", invitations.Accept).Name("invitations.accept")

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Post("/logout", sessions.Destroy).Name("logout")
		route.Get("/", dashboard.Show).Name("dashboard")
		route.Get("/overview", overview.Index).Name("overview.index")
		route.Get("/monitoring", monitoring.Show).Name("monitoring.show")
		route.Get("/schedules", schedules.Index).Name("schedules.index")
		route.Get("/audit-logs", auditlogs.Index).Name("audit-logs.index")
		route.Get("/sessions", devices.Index).Name("sessions.index")
		route.Resource("git-providers", routing.Resource{Index: gitproviders.Index, Store: gitproviders.Store, Destroy: gitproviders.Destroy})
		route.Get("/github-apps/create", githubapps.Create).Name("github-apps.create")
		route.Get("/github-apps/callback", githubapps.Store).Name("github-apps.store")
		route.Get("/github-apps/setup", githubappinstallations.Store).Name("github-app-installations.store")
		route.Get("/git-oauth/{type}", gitoauth.Create).Name("git-oauth.create")
		route.Get("/git-oauth/{type}/callback", gitoauth.Store).Name("git-oauth.callback")
		route.Put("/git-oauth-apps", gitoauthapps.Update).Name("git-oauth-apps.update")
		route.Get("/git-providers/{git_provider}/repos", gitproviderrepos.Index).Name("git-providers.repos.index")
		route.Get("/git-providers/{git_provider}/branches", gitproviderbranches.Index).Name("git-providers.branches.index")

		route.Resource("projects", routing.Resource{
			Index:   projects.Index,
			Store:   projects.Store,
			Show:    projects.Show,
			Update:  projects.Update,
			Destroy: projects.Destroy,
		})
		route.Prefix("/projects/{project}").Name("projects.").Resource("environments", routing.Resource{
			Store: environments.Store,
		})
		route.Resource("environments", routing.Resource{
			Destroy: environments.Destroy,
		})

		route.Prefix("/environments/{environment}").Name("environments.").Resource("services", routing.Resource{
			Store: services.Store,
		})
		route.Prefix("/environments/{environment}").Name("environments.").Resource("databases", routing.Resource{
			Store: databases.Store,
		})
		route.Prefix("/environments/{environment}").Name("environments.").Resource("templates", routing.Resource{
			Store: templates.Store,
		})
		route.Prefix("/environments/{environment}").Name("environments.").Resource("shared-env-vars", routing.Resource{
			Store: sharedenvvars.Store,
		})
		route.Prefix("/environments/{environment}").Name("environments.").Singleton("shared-env", routing.Singleton{
			Update: sharedenvvars.Update,
		})
		route.Resource("shared-env-vars", routing.Resource{Destroy: sharedenvvars.Destroy})
		route.Prefix("/environments/{environment}").Name("environments.").Group(func(route *routing.Router) {
			route.Resource("clones", routing.Resource{Store: environmentclones.Store})
			route.Resource("deployments", routing.Resource{Store: environmentdeployments.Store})
		})
		route.Resource("services", routing.Resource{
			Show:    services.Show,
			Update:  services.Update,
			Destroy: services.Destroy,
		})

		route.Prefix("/services/{service}").Name("services.").Group(func(route *routing.Router) {
			route.Resource("deployments", routing.Resource{Store: deployments.Store})
			route.Resource("domains", routing.Resource{Store: domains.Store})
			route.Singleton("generated-domain", routing.Singleton{Show: generateddomains.Show})
			route.Singleton("details", routing.Singleton{Update: servicedetails.Update})
			route.Singleton("source", routing.Singleton{Update: servicesources.Update})
			route.Post("/drops", servicedrops.Store).Name("drops.store").
				Limits(web.Limits{Uploads: (servicedrops.MaxKB + 1024) << 10}).Timeout(10 * time.Minute)
			route.Resource("redirects", routing.Resource{Store: serviceredirects.Store})
			route.Resource("basic-auths", routing.Resource{Store: servicebasicauths.Store})
			route.Resource("volumes", routing.Resource{Store: servicevolumes.Store})
			route.Resource("env-vars", routing.Resource{Store: envvars.Store})
			route.Singleton("env", routing.Singleton{Update: envvars.Update})
			route.Singleton("running", routing.Singleton{Store: runningservices.Store, Destroy: runningservices.Destroy})
			route.Resource("restarts", routing.Resource{Store: servicerestarts.Store})
			route.Singleton("logs", routing.Singleton{Show: servicelogs.Show})
			route.Singleton("stats", routing.Singleton{Show: servicestats.Show})
			route.Singleton("metrics", routing.Singleton{Show: servicemetrics.Show})
			route.Resource("backups", routing.Resource{Store: servicebackups.Store})
			route.Singleton("backup-policy", routing.Singleton{Update: backuppolicies.Update})
			route.Resource("scheduled-tasks", routing.Resource{Store: scheduledtasks.Store})
			route.Resource("patches", routing.Resource{Store: servicepatches.Store})
			route.Resource("volume-backups", routing.Resource{Store: volumebackups.Store})
			route.Resource("terminals", routing.Resource{Store: terminals.Store})
		})
		route.Resource("terminals", routing.Resource{Show: terminalsessions.Show, Update: terminalsessions.Update, Destroy: terminalsessions.Destroy})
		route.Resource("scheduled-tasks", routing.Resource{Update: scheduledtasks.Update, Destroy: scheduledtasks.Destroy})
		route.Resource("patches", routing.Resource{Update: servicepatches.Update, Destroy: servicepatches.Destroy})
		route.Resource("volume-backups", routing.Resource{Update: volumebackups.Update, Destroy: volumebackups.Destroy})
		route.Prefix("/volume-backups/{volume_backup}").Name("volume-backups.").Group(func(route *routing.Router) {
			route.Resource("runs", routing.Resource{Store: volumebackupruns.Store})
		})
		route.Prefix("/scheduled-tasks/{scheduled_task}").Name("scheduled-tasks.").Group(func(route *routing.Router) {
			route.Resource("runs", routing.Resource{Store: scheduledtaskruns.Store})
		})

		route.Resource("deployments", routing.Resource{Show: deployments.Show})
		route.Prefix("/deployments/{deployment}").Name("deployments.").Group(func(route *routing.Router) {
			route.Singleton("log", routing.Singleton{Show: deploymentlogs.Show})
			route.Singleton("cancellation", routing.Singleton{Store: deploymentcancellations.Store})
			route.Singleton("rollback", routing.Singleton{Store: rollbacks.Store})
		})
		route.Resource("domains", routing.Resource{Update: domains.Update, Destroy: domains.Destroy})
		route.Resource("redirects", routing.Resource{Destroy: serviceredirects.Destroy})
		route.Resource("basic-auths", routing.Resource{Destroy: servicebasicauths.Destroy})
		route.Resource("volumes", routing.Resource{Destroy: servicevolumes.Destroy})
		route.Get("/domains/{domain}/dns", domaindns.Show).Name("domains.dns")
		route.Resource("env-vars", routing.Resource{Destroy: envvars.Destroy})

		route.Get("/team", teams.Show).Name("team.show")
		route.Post("/teams", teams.Store).Name("teams.store")
		route.Put("/current-team", currentteam.Update).Name("current-team.update")
		route.Patch("/members/{membership}", members.Update).Name("members.update")
		route.Delete("/members/{membership}", members.Destroy).Name("members.destroy")
		route.Resource("invitations", routing.Resource{Store: invitations.Store, Destroy: invitations.Destroy})

		route.Get("/account", account.Show).Name("account.show")
		route.Put("/account/password", passwords.Update).Name("account.password.update")
		route.Delete("/account/other-devices", passwords.Destroy).Name("account.other-devices.destroy")
		route.Delete("/account/devices/{ref}", devicesessions.Destroy).Name("account.devices.destroy")
		route.Post("/account/two-factor", twofactor.Store).Name("account.two-factor.store")
		route.Put("/account/two-factor", twofactor.Update).Name("account.two-factor.update")
		route.Delete("/account/two-factor", twofactor.Destroy).Name("account.two-factor.destroy")
		route.Resource("api-tokens", routing.Resource{Store: apitokens.Store, Destroy: apitokens.Destroy})

		route.Resource("servers", routing.Resource{Index: servers.Index, Store: servers.Store, Show: servers.Show, Destroy: servers.Destroy})
		route.Get("/servers/{server}/metrics", servermetrics.Show).Name("servers.metrics.show")
		route.Post("/servers/{server}/validation", servervalidations.Store).Name("servers.validation.store")
		route.Post("/servers/{server}/bootstrap", serverbootstraps.Store).Name("servers.bootstrap.store")
		route.Delete("/servers/{server}/host-key", serverhostkeys.Destroy).Name("servers.host-key.destroy")
		route.Get("/notifications", notifications.Index).Name("notifications.index")
		route.Resource("notification-channels", routing.Resource{Store: channels.Store, Destroy: channels.Destroy})
		route.Post("/notification-channels/{notification_channel}/test", channeltests.Store).Name("notification-channels.test.store")
		route.Get("/backups", backups.Index).Name("backups.index")
		route.Post("/backups/{backup}/restore", backuprestores.Store).Name("backups.restore.store")
		route.Resource("backup-destinations", routing.Resource{Store: backupdestinations.Store, Destroy: backupdestinations.Destroy})
		route.Post("/platform-backups", platformbackups.Store).Name("platform-backups.store")
		route.Singleton("settings", routing.Singleton{Show: platformsettings.Show, Update: platformsettings.Update})
		route.Singleton("proxy", routing.Singleton{Store: proxies.Store})
		route.Singleton("panel-update", routing.Singleton{Store: panelupdates.Store})
		route.Resource("alert-rules", routing.Resource{Store: alertrules.Store, Update: alertrules.Update, Destroy: alertrules.Destroy})
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
