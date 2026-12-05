package services

import (
	"errors"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// NewService with no source_type is an application without a source yet; it's chosen afterwards on the service page.
type NewService struct {
	Name          string     `json:"name"`
	Description   *string    `json:"description"`
	SourceType    string     `json:"source_type"`
	Image         string     `json:"image"`
	GitRepoURL    *string    `json:"git_repo_url"`
	GitBranch     *string    `json:"git_branch"`
	GitToken      *string    `json:"git_token"`
	InternalPort  *int64     `json:"internal_port"`
	ServerID      *uuid.UUID `json:"server_id"`
	ComposeFile   *string    `json:"compose_file"`
	GitProviderID *uuid.UUID `json:"git_provider_id"`
}

func (f *NewService) Rules() validation.Rules {
	git := f.SourceType == models.SourceGit
	compose := f.SourceType == models.SourceCompose

	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(60)),
		rule.Field(&f.Description, rule.Max(500)),
		rule.Field(&f.SourceType, rule.In(models.SourceImage, models.SourceGit, models.SourceCompose)),
		rule.Field(&f.Image, rule.When(f.SourceType == models.SourceImage, rule.Required), rule.Max(255), rule.Regex(models.ImagePattern)),
		rule.Field(&f.ComposeFile, rule.When(compose, rule.Required), rule.Max(100_000)),
		rule.Field(&f.GitRepoURL, rule.When(git, rule.Required), rule.Max(500), rule.URLSchemes("https")),
		rule.Field(&f.GitBranch, rule.When(git, rule.Required), rule.Max(255), rule.Regex(models.BranchPattern)),
		rule.Field(&f.GitToken, rule.Max(1000)),
		rule.Field(&f.InternalPort, rule.Between(1, 65535)),
	)
}

// ServiceSettings are how the service runs; where its code comes from is servicesources'.
type ServiceSettings struct {
	DockerfilePath    string   `json:"dockerfile_path"`
	InternalPort      *int64   `json:"internal_port"`
	StartCommand      *string  `json:"start_command"`
	HealthcheckPath   *string  `json:"healthcheck_path"`
	PreDeployCommand  *string  `json:"pre_deploy_command"`
	PostDeployCommand *string  `json:"post_deploy_command"`
	AutoDeploy        bool     `json:"auto_deploy"`
	PreviewsEnabled   bool     `json:"previews_enabled"`
	Replicas          int64    `json:"replicas"`
	CPULimit          *float64 `json:"cpu_limit"`
	MemoryLimitMB     *int64   `json:"memory_limit_mb"`
	RestartPolicy     string   `json:"restart_policy"`
	ComposeFile       *string  `json:"compose_file"`

	git     bool
	compose bool
}

func (f *ServiceSettings) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ComposeFile, rule.When(f.compose, rule.Required), rule.Max(100_000)),
		rule.Field(&f.Replicas, rule.Between(0, 10)),
		rule.Field(&f.DockerfilePath, rule.When(f.git, rule.Required), rule.Max(255), rule.Regex(models.RelativePathPattern)),
		rule.Field(&f.InternalPort, rule.Between(1, 65535)),
		rule.Field(&f.StartCommand, rule.Max(1000)),
		rule.Field(&f.HealthcheckPath, rule.Max(255), rule.Regex(`^/[A-Za-z0-9._~/?=&%-]*$`)),
		rule.Field(&f.PreDeployCommand, rule.Max(1000)),
		rule.Field(&f.PostDeployCommand, rule.Max(1000)),
		rule.Field(&f.CPULimit, rule.Between(0.01, 256)),
		rule.Field(&f.MemoryLimitMB, rule.Between(6, 1048576)),
		rule.Field(&f.RestartPolicy, rule.Required, rule.In(models.RestartPolicies...)),
	)
}

// DeleteOptions comes from the query string, since the delete dialog (which asks for the service's name) sends it there.
type DeleteOptions struct {
	DeleteVolume bool `json:"delete_volume"`
}

func (f *DeleteOptions) Rules() validation.Rules { return validation.For(f) }

func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}

	environment, err := models.TeamEnvironments(m.TeamID).FromRoute(r, "environment")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[NewService]()
	if err != nil {
		return web.Fail(err)
	}
	if form.SourceType == "" {
		form.SourceType = models.SourceImage
	}
	if err := actions.EnsureHostnameFree(r, environment.ID, form.Name); errors.Is(err, actions.ErrHostnameTaken) {
		return web.Invalid("name", err.Error())
	} else if err != nil {
		return web.Fail(err)
	}

	if form.ServerID != nil {
		if owned, err := models.TeamServers(m.TeamID).WhereEq("id", *form.ServerID).Exists(r); err != nil || !owned {
			return web.Invalid("server_id", "Choose one of your team's servers.")
		}
	}
	if form.SourceType != models.SourceGit {
		form.GitProviderID = nil
	}
	if form.GitProviderID != nil {
		if err := actions.CheckGitProvider(r, m.TeamID, *form.GitProviderID, *form.GitRepoURL); err != nil {
			return web.Invalid("git_repo_url", err.Error())
		}
		form.GitToken = nil
	}
	if form.SourceType == models.SourceCompose {
		if _, err := actions.ValidateCompose(r, *form.ComposeFile); err != nil {
			return invalidCompose(err)
		}
		form.Image = ""
	} else {
		form.ComposeFile = nil
	}

	secret, err := actions.NewWebhookSecret()
	if err != nil {
		return web.Fail(err)
	}

	service := models.Service{
		EnvironmentID: environment.ID,
		ServerID:      form.ServerID,
		Name:          form.Name,
		Description:   form.Description,
		SourceType:    form.SourceType,
		Image:         form.Image,
		GitRepoURL:    form.GitRepoURL,
		GitBranch:     form.GitBranch,
		InternalPort:  form.InternalPort,
		ComposeFile:   form.ComposeFile,
		GitProviderID: form.GitProviderID,
		AutoDeploy:    form.GitProviderID != nil,
		WebhookSecret: new(crypt.NewEncrypted(secret)),
	}
	if form.GitToken != nil {
		service.GitToken = new(crypt.NewEncrypted(*form.GitToken))
	}
	if err := model.Create(r, &service); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "service.created", subject(&service), map[string]any{"image": service.Image}); err != nil {
		return web.Fail(err)
	}
	if err := actions.RegisterWebhook(r, &service); err != nil {
		inertia.Flash(r, "toast", "Service created, but the webhook couldn't be added ("+err.Error()+"). Add it from the Advanced tab, or give the token webhook permission.")
	}

	return web.RedirectRoute("services.show", "service", service.ID)
}

func Show(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	service, err := models.TeamServices(m.TeamID).
		With("environment.project", "domains", "server", "redirects", "basic_auths", "volumes").
		WithQuery("env_vars", func(q *model.Builder[models.EnvVar]) *model.Builder[models.EnvVar] { return q.OrderBy("key") }).
		FromRoute(r, "service")
	if err != nil {
		return web.Fail(err)
	}

	deployments, err := model.Query[models.Deployment]().
		Select("id", "service_id", "trigger_type", "image", "commit_sha", "commit_message", "rollback_of", "status", "error", "started_at", "finished_at", "created_at", "updated_at").
		WhereEq("service_id", service.ID).
		Latest("created_at").
		Limit(20).
		Get[models.Deployment](r)
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{
		"service":     service,
		"envValues":   visibleEnvValues(service.EnvVars),
		"deployments": deployments,
		"canOperate":  m.CanOperate(),
		"hasGitToken": service.GitToken != nil && service.GitToken.Value != "",
	}
	if _, isDatabase := service.Engine(); !isDatabase && !service.IsCompose() {
		providers, err := models.TeamGitProviders(m.TeamID).OrderBy("name").Get(r)
		if err != nil {
			return web.Fail(err)
		}
		props["gitProviders"] = providers
	}
	if m.CanOperate() && service.WebhookSecret != nil {
		webhookURL, err := urls.Route(r, "webhooks.store", "service", service.ID)
		if err != nil {
			return web.Fail(err)
		}
		props["webhook"] = map[string]string{"url": webhookURL, "secret": service.WebhookSecret.Value}
	}

	if service.IsCompose() && service.ComposeFile != nil {
		names, err := actions.ValidateCompose(r, *service.ComposeFile)
		if err != nil && !errors.Is(err, actions.ErrComposeRejected) {
			return web.Fail(err)
		}
		props["composeServices"] = names
	}

	tasks, err := model.Query[models.ScheduledTask]().WhereEq("service_id", service.ID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	ids := make([]any, len(tasks))
	for i, task := range tasks {
		ids[i] = task.ID
	}
	runs := []models.ScheduledTaskRun{}
	if len(ids) > 0 {
		if runs, err = model.Query[models.ScheduledTaskRun]().WhereIn("scheduled_task_id", ids).Latest("created_at").Limit(30).Get(r); err != nil {
			return web.Fail(err)
		}
	}
	props["tasks"], props["taskRuns"] = tasks, runs

	if _, isDatabase := service.Engine(); !isDatabase && !service.IsCompose() {
		patches, err := model.Query[models.ServicePatch]().WhereEq("service_id", service.ID).OrderBy("file_path").Get(r)
		if err != nil {
			return web.Fail(err)
		}
		volumeBackups, err := model.Query[models.VolumeBackup]().With("volume").WhereEq("service_id", service.ID).OrderBy("name").Get(r)
		if err != nil {
			return web.Fail(err)
		}
		archives, err := model.Query[models.Backup]().WhereEq("service_id", service.ID).WhereNotNull("volume_backup_id").Latest("created_at").Limit(30).Get(r)
		if err != nil {
			return web.Fail(err)
		}
		destinations, err := models.TeamDestinations(m.TeamID).OrderBy("name").Get(r)
		if err != nil {
			return web.Fail(err)
		}
		props["patches"], props["volumeBackups"], props["volumeArchives"], props["destinations"] = patches, volumeBackups, archives, destinations
	}

	if engine, ok := service.Engine(); ok {
		database := map[string]any{"engine": engine.Name, "host": service.Slug(), "port": engine.Port, "restorable": len(engine.Restore) > 0}
		database["images"] = engine.Images
		if m.CanOperate() {
			database["url"] = actions.DatabaseURL(&service)
			env := map[string]string{}
			for _, v := range service.EnvVars {
				env[v.Key] = v.Value.Value
			}
			database["user"], database["password"], database["name"] = env[engine.UserKey], env[engine.PasswordKey], env[engine.DatabaseKey]
		}
		props["database"] = database

		backups, err := model.Query[models.Backup]().WhereEq("service_id", service.ID).Latest("created_at").Limit(30).Get(r)
		if err != nil {
			return web.Fail(err)
		}
		props["backups"] = backups

		policy, err := model.Query[models.BackupPolicy]().WhereEq("service_id", service.ID).Get(r)
		if err != nil {
			return web.Fail(err)
		}
		props["backupPolicy"] = nil
		if len(policy) > 0 {
			props["backupPolicy"] = policy[0]
		}

		destinations, err := models.TeamDestinations(m.TeamID).OrderBy("name").Get(r)
		if err != nil {
			return web.Fail(err)
		}
		props["destinations"] = destinations
	}

	return inertia.Render("Services/Show", props)
}

func Update(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}

	service, err := models.TeamServices(m.TeamID).FromRoute(r, "service")
	if err != nil {
		return web.Fail(err)
	}

	form := ServiceSettings{git: service.Builds(), compose: service.IsCompose()}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	if service.IsCompose() {
		if _, err := actions.ValidateCompose(r, *form.ComposeFile); err != nil {
			return invalidCompose(err)
		}
	}

	values := db.Values{
		"internal_port":       form.InternalPort,
		"start_command":       form.StartCommand,
		"healthcheck_path":    form.HealthcheckPath,
		"pre_deploy_command":  form.PreDeployCommand,
		"post_deploy_command": form.PostDeployCommand,
		"auto_deploy":         form.AutoDeploy,
		"cpu_limit":           form.CPULimit,
		"memory_limit_mb":     form.MemoryLimitMB,
		"restart_policy":      form.RestartPolicy,
		"needs_redeploy":      true,
	}
	if service.IsCompose() {
		values["compose_file"] = form.ComposeFile
	}
	if _, isDatabase := service.Engine(); !isDatabase && !service.IsCompose() && form.Replicas > 0 {
		values["replicas"] = form.Replicas
	}
	if service.BuildsFromGit() && service.PreviewOf == nil {
		values["previews_enabled"] = form.PreviewsEnabled
	}
	if service.Builds() {
		values["dockerfile_path"] = form.DockerfilePath
	}

	if err := model.Update(r, &service, values); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "service.updated", subject(&service), nil); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Settings saved. Redeploy to apply them.")

	return web.RedirectRoute("services.show", "service", service.ID)
}

func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}

	service, err := models.TeamServices(m.TeamID).With("environment").FromRoute(r, "service")
	if err != nil {
		return web.Fail(err)
	}

	options, err := r.Query[DeleteOptions]()
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.DeleteService(r, &service, options.DeleteVolume); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "service.deleted", subject(&service), map[string]any{"name": service.Name, "deleted_volume": options.DeleteVolume}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("projects.show", "project", service.Environment.ProjectID)
}

// visibleEnvValues sends only non-secret values to the browser...
func visibleEnvValues(vars []models.EnvVar) map[int64]string {
	values := make(map[int64]string)
	for _, v := range vars {
		if !v.IsSecret {
			values[v.ID] = v.Value.Value
		}
	}

	return values
}

func subject(s *models.Service) actions.Subject {
	return actions.Subject{Type: "service", ID: s.ID.String()}
}

func invalidCompose(err error) *web.Response {
	if errors.Is(err, actions.ErrComposeRejected) {
		return web.Invalid("compose_file", err.Error())
	}

	return web.Fail(err)
}
