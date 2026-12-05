package actions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/docker"
	"app/git"
	"app/models"
	"app/services"
)

var (
	ErrDeploymentInProgress = errors.New("a deployment of this service is already in progress")
	ErrNoSource             = errors.New("choose where this service's code comes from in General → Provider first")
	ErrNotRollbackable      = errors.New("only a successful deployment can be rolled back to")
	errCanceled             = errors.New("the deployment was canceled")
)

const (
	healthTimeout = 90 * time.Second
	keptImages    = 5
)

// Deploy queues a deployment of the service's current source.
func Deploy(ctx context.Context, svc *models.Service, user *models.User, trigger string) (*models.Deployment, error) {
	if !svc.HasSource() {
		return nil, ErrNoSource
	}
	deployment := models.Deployment{ServiceID: svc.ID, TriggerType: trigger}
	switch {
	case svc.IsCompose():
		deployment.Image, deployment.ComposeFile = "compose", svc.ComposeFile
	case !svc.Builds():
		deployment.Image = svc.Image
	}

	return queueDeployment(ctx, svc, user, deployment)
}

// Rollback queues a deployment that reruns the image of an earlier successful deployment without building.
func Rollback(ctx context.Context, svc *models.Service, target *models.Deployment, user *models.User) (*models.Deployment, error) {
	if target.Status != models.DeploymentSuccess || target.Image == "" {
		return nil, ErrNotRollbackable
	}

	return queueDeployment(ctx, svc, user, models.Deployment{
		ServiceID:     svc.ID,
		TriggerType:   "rollback",
		Image:         target.Image,
		CommitSHA:     target.CommitSHA,
		CommitMessage: target.CommitMessage,
		ComposeFile:   target.ComposeFile,
		RollbackOf:    &target.ID,
	})
}

// CancelDeployment marks an active deployment canceled; the running job notices and stops its processes.
func CancelDeployment(ctx context.Context, deployment *models.Deployment) (bool, error) {
	changed, err := model.Query[models.Deployment]().
		WhereEq("id", deployment.ID).
		WhereIn("status", models.ActiveDeploymentStatuses).
		Update(ctx, db.Values{"status": models.DeploymentCanceled, "finished_at": date.Now(ctx)})

	return changed > 0, err
}

// queueDeployment holds a per-service lock, so two triggers can't both pass the in-progress check...
func queueDeployment(ctx context.Context, svc *models.Service, user *models.User, deployment models.Deployment) (*models.Deployment, error) {
	deployment.Status = models.DeploymentQueued
	if user != nil {
		deployment.TriggeredBy = &user.ID
	}

	acquired, err := cache.Lock("deploy:"+svc.ID.String(), 10*time.Second).Run(ctx, func(ctx context.Context) error {
		active, err := model.Query[models.Deployment]().
			WhereEq("service_id", svc.ID).
			WhereIn("status", models.ActiveDeploymentStatuses).
			Exists(ctx)
		if err != nil {
			return err
		}
		if active {
			return ErrDeploymentInProgress
		}

		return model.Create(ctx, &deployment)
	})
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, ErrDeploymentInProgress
	}

	if _, err := queue.Dispatch(ctx, RunDeployment{DeploymentID: deployment.ID}); err != nil {
		return nil, err
	}

	return &deployment, nil
}

type RunDeployment struct {
	DeploymentID uuid.UUID
}

func (RunDeployment) JobName() string { return "deployments.run" }

func (RunDeployment) JobOptions() queue.Options {
	return queue.Options{Timeout: 45 * time.Minute}
}

func (j RunDeployment) Handle(ctx context.Context) error {
	deployment, err := model.Query[models.Deployment]().With("service.domains", "service.env_vars", "service.redirects", "service.basic_auths", "service.volumes").Find(ctx, j.DeploymentID)
	if err != nil {
		return err
	}
	if deployment.Status != models.DeploymentQueued {
		return nil
	}

	runCtx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	go watchForCancel(runCtx, stop, deployment.ID)

	runErr := run(runCtx, &deployment)

	if context.Cause(runCtx) == errCanceled {
		appendLog(ctx, deployment.ID, "\nDeployment canceled.\n")

		return nil
	}

	values := db.Values{"status": models.DeploymentSuccess, "finished_at": date.Now(ctx)}
	if runErr != nil {
		values["status"] = models.DeploymentFailed
		values["error"] = runErr.Error()
		appendLog(ctx, deployment.ID, "\nDeployment failed: "+runErr.Error()+"\n")
	}

	if err := model.Update(ctx, &deployment, values); err != nil {
		return err
	}
	if runErr != nil {
		if err := RecordDeploymentFailure(ctx, deployment.Service, &deployment); err != nil {
			slog.WarnContext(ctx, "deployment failure notification", "error", err)
		}
	}

	return nil
}

func watchForCancel(ctx context.Context, stop context.CancelCauseFunc, id uuid.UUID) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		canceled, err := model.Query[models.Deployment]().WhereEq("id", id).WhereEq("status", models.DeploymentCanceled).Exists(ctx)
		if err == nil && canceled {
			stop(errCanceled)

			return
		}
	}
}

func run(ctx context.Context, deployment *models.Deployment) error {
	svc := deployment.Service
	engine, err := EngineFor(ctx, svc)
	if err != nil {
		return err
	}
	container := deployment.Container(svc)
	log := deploymentLog{ctx: context.WithoutCancel(ctx), id: deployment.ID}

	if err := engine.EnsureNetwork(ctx, engine.Network, svc.NetworkName()); err != nil {
		return fmt.Errorf("creating the networks: %w", err)
	}

	if svc.IsCompose() {
		return runCompose(ctx, engine, deployment, log)
	}

	switch {
	case svc.Builds() && deployment.RollbackOf == nil:
		if err := build(ctx, deployment, log); err != nil {
			return err
		}
	case !svc.Builds():
		log.Printf("Pulling %s...\n", deployment.Image)
		if err := engine.Pull(ctx, deployment.Image, log); err != nil {
			return fmt.Errorf("pulling the image: %w", err)
		}
	}

	if err := setStatus(ctx, deployment, models.DeploymentDeploying, db.Values{"container_name": container}); err != nil {
		return err
	}

	env, err := ServiceEnv(ctx, svc, false)
	if err != nil {
		return err
	}
	envFile, err := docker.WriteEnvFile("", env)
	if err != nil {
		return fmt.Errorf("writing env vars: %w", err)
	}
	defer os.Remove(envFile)

	if svc.PreDeployCommand != nil {
		log.Printf("Running pre-deploy command...\n")
		if err := engine.RunOnce(ctx, svc.NetworkName(), deployment.Image, envFile, shell(*svc.PreDeployCommand), log); err != nil {
			return fmt.Errorf("pre-deploy command: %w", err)
		}
	}

	// Two database servers must never share a data directory, so a database trades a moment of downtime for safety.
	if _, isDatabase := svc.Engine(); isDatabase {
		log.Printf("Stopping the previous database container...\n")
		if err := removeOldContainers(ctx, engine, svc, container); err != nil {
			return fmt.Errorf("stopping the previous container: %w", err)
		}
	}

	log.Printf("Starting container %s...\n", container)
	wildcard, err := wildcardBase(ctx, engine)
	if err != nil {
		return err
	}
	// Every replica must be healthy before the old containers go, so a failed deploy leaves the old ones serving.
	replicas := svc.ReplicaNames(container)
	for _, name := range replicas {
		if err := engine.Run(ctx, containerSpec(svc, deployment, name, envFile, engine.Network, wildcard)); err != nil {
			_ = engine.Remove(context.WithoutCancel(ctx), replicas...)
			return fmt.Errorf("starting the container: %w", err)
		}
	}
	for _, name := range replicas {
		if err := waitUntilHealthy(ctx, engine, svc, name); err != nil {
			_ = engine.Remove(context.WithoutCancel(ctx), replicas...)
			return err
		}
	}
	log.Printf("%d container(s) healthy.\n", len(replicas))

	if svc.PostDeployCommand != nil {
		log.Printf("Running post-deploy command...\n")
		if err := engine.Exec(ctx, container, shell(*svc.PostDeployCommand), log); err != nil {
			log.Printf("Warning: post-deploy command failed: %v\n", err)
		}
	}

	if err := removeOldContainers(ctx, engine, svc, replicas...); err != nil {
		log.Printf("Warning: could not remove old containers: %v\n", err)
	}
	if svc.Builds() {
		pruneImages(ctx, engine, svc, deployment.Image)
	}

	return model.Update(ctx, svc, db.Values{
		"status":         models.ServiceRunning,
		"container_name": container,
		"needs_redeploy": false,
	})
}

func build(ctx context.Context, deployment *models.Deployment, log deploymentLog) error {
	svc := deployment.Service
	if svc.SourceType == models.SourceGit && (svc.GitRepoURL == nil || svc.GitBranch == nil) {
		return errors.New("the service has no git repository configured")
	}
	if err := setStatus(ctx, deployment, models.DeploymentBuilding, nil); err != nil {
		return err
	}

	dir := filepath.Join(services.From(ctx).BuildDir, deployment.ID.String())
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	var commit git.Commit
	if svc.SourceType == models.SourceDrop {
		log.Printf("Unpacking the uploaded code...\n")
		digest, err := ExtractDrop(DropPath(ctx, svc), dir)
		if err != nil {
			return fmt.Errorf("unpacking the upload: %w", err)
		}
		commit = git.Commit{SHA: digest, Message: "Uploaded code"}
	} else {
		token, err := gitToken(ctx, svc)
		if err != nil {
			return err
		}
		log.Printf("Cloning %s (%s)...\n", *svc.GitRepoURL, *svc.GitBranch)
		if err := git.Clone(ctx, *svc.GitRepoURL, *svc.GitBranch, token, dir, log); err != nil {
			return fmt.Errorf("cloning the repository: %w", err)
		}
		if commit, err = git.Head(ctx, dir); err != nil {
			return fmt.Errorf("reading the commit: %w", err)
		}
	}

	if err := applyPatches(ctx, svc, dir, log); err != nil {
		return err
	}

	tag := deployment.ImageTag(svc)
	if err := model.Update(ctx, deployment, db.Values{
		"image":          tag,
		"commit_sha":     commit.SHA,
		"commit_message": commit.Message,
	}); err != nil {
		return err
	}

	log.Printf("Building %s at %s...\n", tag, commit.SHA)
	engine, err := EngineFor(ctx, svc)
	if err != nil {
		return err
	}
	args, err := ServiceEnv(ctx, svc, true)
	if err != nil {
		return err
	}

	return engine.Build(ctx, docker.Build{
		Context:    filepath.Join(dir, svc.BuildPath),
		Dockerfile: filepath.Join(dir, svc.BuildPath, svc.DockerfilePath),
		Tag:        tag,
		Labels:     []string{docker.Managed, ServiceLabel(svc)},
		Args:       args,
	}, log)
}

func setStatus(ctx context.Context, deployment *models.Deployment, status models.DeploymentStatus, values db.Values) error {
	if values == nil {
		values = db.Values{}
	}
	values["status"] = status
	if deployment.StartedAt == nil {
		values["started_at"] = date.Now(ctx)
	}

	_, err := model.Query[models.Deployment]().
		WhereEq("id", deployment.ID).
		WhereIn("status", models.ActiveDeploymentStatuses).
		Update(ctx, values)

	return err
}

// routeGuards are the redirects and logins every domain of the service applies.
func routeGuards(svc *models.Service) ([]docker.Redirect, []string) {
	redirects := make([]docker.Redirect, 0, len(svc.Redirects))
	for _, r := range svc.Redirects {
		redirects = append(redirects, docker.Redirect{Regex: r.Regex, Replacement: r.Replacement, Permanent: r.Permanent})
	}
	users := make([]string, 0, len(svc.BasicAuths))
	for _, a := range svc.BasicAuths {
		users = append(users, a.Username+":"+a.PasswordHash)
	}

	return redirects, users
}

func containerSpec(svc *models.Service, deployment *models.Deployment, name, envFile, network, wildcard string) docker.Container {
	redirects, users := routeGuards(svc)
	routes := make([]docker.Route, 0, len(svc.Domains))
	for _, domain := range svc.Domains {
		port := domain.Port
		if port == nil {
			port = svc.InternalPort
		}
		if port == nil {
			continue
		}

		routes = append(routes, docker.Route{
			Name:         "d" + strings.ReplaceAll(domain.ID.String(), "-", ""),
			Host:         domain.Host,
			PathPrefix:   domain.PathPrefix,
			Port:         *port,
			HTTPS:        domain.HTTPSEnabled,
			Wildcard:     coveredBy(wildcard, domain.Host),
			StripPath:    domain.StripPath,
			InternalPath: domain.InternalPath,
			NoResolver:   domain.CertificateType == models.CertificateNone,
			WWW:          domain.WWWRedirect,
			Redirects:    redirects,
			Users:        users,
		})
	}

	labels := append([]string{
		ServiceLabel(svc),
		"paas.deployment=" + deployment.ID.String(),
	}, docker.TraefikLabels(network, routes)...)

	// Only services with a domain join the shared proxy network; everything else stays private to its environment.
	networks := []docker.Network{{Name: svc.NetworkName(), Aliases: []string{svc.Hostname(), svc.Slug()}}}
	if len(routes) > 0 {
		networks = append(networks, docker.Network{Name: network})
	}

	var command []string
	var volumes []string
	engine, isDatabase := svc.Engine()
	if isDatabase {
		command = engine.Command
		if svc.VolumeName != nil {
			volumes = []string{*svc.VolumeName + ":" + engine.DataDir}
		}
	}
	if svc.StartCommand != nil {
		command = strings.Fields(*svc.StartCommand)
	}
	for _, v := range svc.Volumes {
		volumes = append(volumes, v.DockerName(svc)+":"+v.MountPath)
	}

	return docker.Container{
		Name:          name,
		Image:         deployment.Image,
		Labels:        labels,
		EnvFile:       envFile,
		Command:       command,
		RestartPolicy: svc.RestartPolicy,
		CPUs:          svc.CPULimit,
		MemoryMB:      svc.MemoryLimitMB,
		Networks:      networks,
		Volumes:       volumes,
	}
}

// envMap returns the build-time or the runtime variables.
func envMap(svc *models.Service, buildTime bool) map[string]string {
	env := make(map[string]string, len(svc.EnvVars))
	for _, v := range svc.EnvVars {
		if v.IsBuildTime == buildTime {
			env[v.Key] = v.Value.Value
		}
	}

	return env
}

// shell runs the user's command inside their own container, where a shell is no risk to the host...
func shell(command string) []string {
	return []string{"sh", "-c", command}
}

func waitUntilHealthy(ctx context.Context, engine docker.Engine, svc *models.Service, container string) error {
	deadline := time.Now().Add(healthTimeout)
	var lastErr error

	for {
		status, health, err := engine.State(ctx, container)
		if err != nil {
			return fmt.Errorf("inspecting the container: %w", err)
		}

		switch {
		case status == "exited" || status == "dead" || health == "unhealthy":
			return fmt.Errorf("the container stopped (%s %s)", status, health)
		case status == "running" && (health == "" || health == "healthy"):
			if lastErr = checkHTTP(ctx, engine, svc, container); lastErr == nil {
				return nil
			}
		}

		if time.Now().After(deadline) {
			return errors.Join(fmt.Errorf("the container wasn't healthy after %s", healthTimeout), lastErr)
		}

		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-time.After(2 * time.Second):
		}
	}
}

func checkHTTP(ctx context.Context, engine docker.Engine, svc *models.Service, container string) error {
	if svc.HealthcheckPath == nil || svc.InternalPort == nil {
		return nil
	}

	return engine.CheckHTTP(ctx, svc.NetworkName(), container, *svc.InternalPort, *svc.HealthcheckPath)
}

func removeOldContainers(ctx context.Context, engine docker.Engine, svc *models.Service, current ...string) error {
	containers, err := engine.Containers(ctx, ServiceLabel(svc))
	if err != nil {
		return err
	}

	return engine.Remove(ctx, slices.DeleteFunc(containers, func(name string) bool { return slices.Contains(current, name) })...)
}

// pruneImages keeps the newest built images for rollbacks; docker refuses to remove one a container still uses...
func pruneImages(ctx context.Context, engine docker.Engine, svc *models.Service, current string) {
	images, err := engine.Images(ctx, ServiceLabel(svc))
	if err != nil || len(images) <= keptImages {
		return
	}

	for _, image := range images[keptImages:] {
		if image != current {
			_ = engine.RemoveImages(ctx, image)
		}
	}
}

type deploymentLog struct {
	ctx context.Context
	id  uuid.UUID
}

func (l deploymentLog) Write(p []byte) (int, error) {
	appendLog(l.ctx, l.id, string(p))

	return len(p), nil
}

func (l deploymentLog) Printf(format string, args ...any) {
	appendLog(l.ctx, l.id, fmt.Sprintf(format, args...))
}

func appendLog(ctx context.Context, id uuid.UUID, text string) {
	_, _ = model.Query[models.Deployment]().WhereEq("id", id).Update(ctx, db.Values{"log": db.Raw("log || ?", text)})
}

func runCompose(ctx context.Context, engine docker.Engine, deployment *models.Deployment, log deploymentLog) error {
	svc := deployment.Service
	if deployment.ComposeFile == nil {
		return errors.New("the deployment has no compose file")
	}

	names, err := ValidateCompose(ctx, *deployment.ComposeFile)
	if err != nil {
		return err
	}
	if err := setStatus(ctx, deployment, models.DeploymentDeploying, nil); err != nil {
		return err
	}

	dir := filepath.Join(services.From(ctx).BuildDir, deployment.ID.String())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	wildcard, err := wildcardBase(ctx, engine)
	if err != nil {
		return err
	}
	override, err := composeOverride(svc, deployment, names, engine.Network, wildcard)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.yml"), []byte(*deployment.ComposeFile), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "paas.override.json"), override, 0o600); err != nil {
		return err
	}

	log.Printf("Starting %d compose services (%s)...\n", len(names), strings.Join(names, ", "))
	env, err := ServiceEnv(ctx, svc, false)
	if err != nil {
		return err
	}
	if err := engine.ComposeUp(ctx, svc.Slug(), dir, []string{"compose.yml", "paas.override.json"}, env, log); err != nil {
		return fmt.Errorf("docker compose up: %w", err)
	}
	log.Printf("All services are up.\n")

	return model.Update(ctx, svc, db.Values{"status": models.ServiceRunning, "needs_redeploy": false})
}

// wildcardBase is the base domain when the engine's proxy can issue *.base certificates: the local proxy, once a
// DNS token is set.
func wildcardBase(ctx context.Context, engine docker.Engine) (string, error) {
	if engine.Host != "" {
		return "", nil
	}
	token, err := models.Setting(ctx, models.SettingCloudflareToken)
	if err != nil || token == "" {
		return "", err
	}

	return models.Setting(ctx, models.SettingBaseDomain)
}

func coveredBy(wildcard, host string) string {
	if docker.WildcardCovers(wildcard, host) {
		return wildcard
	}

	return ""
}
