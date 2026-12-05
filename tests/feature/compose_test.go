package feature_test

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/process"
	"go.laravel.com/processtest"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

const goodCompose = `services:
  web:
    image: nginx:alpine
    environment:
      PASSWORD: ${DB_PASSWORD}
    volumes:
      - html:/usr/share/nginx/html
    depends_on: [cache]
  cache:
    image: redis:7-alpine
volumes:
  html:
`

func TestComposeFilesThatReachTheHostAreRejected(t *testing.T) {
	client := tests.New(t)

	names, err := actions.ValidateCompose(client.Context(), goodCompose)
	if err != nil || strings.Join(names, ",") != "cache,web" {
		t.Fatalf("expected the good file to pass with its services, got %v (%v)", names, err)
	}

	for reason, content := range map[string]string{
		"privileged":     "services:\n  a:\n    image: alpine\n    privileged: true\n",
		"bind mount":     "services:\n  a:\n    image: alpine\n    volumes:\n      - /:/host\n",
		"docker socket":  "services:\n  a:\n    image: alpine\n    volumes:\n      - /var/run/docker.sock:/var/run/docker.sock\n",
		"host network":   "services:\n  a:\n    image: alpine\n    network_mode: host\n",
		"pid host":       "services:\n  a:\n    image: alpine\n    pid: host\n",
		"cap_add":        "services:\n  a:\n    image: alpine\n    cap_add: [SYS_ADMIN]\n",
		"devices":        "services:\n  a:\n    image: alpine\n    devices: [/dev/sda]\n",
		"build":          "services:\n  a:\n    build: .\n",
		"include":        "include:\n  - /etc/other.yml\nservices:\n  a:\n    image: alpine\n",
		"extends":        "services:\n  a:\n    extends:\n      file: /etc/x.yml\n      service: b\n",
		"env_file":       "services:\n  a:\n    image: alpine\n    env_file: /etc/hosts\n",
		"traefik label":  "services:\n  a:\n    image: alpine\n    labels:\n      traefik.http.routers.x.rule: Host(`bank.example`)\n",
		"bind volume":    "services:\n  a:\n    image: alpine\n    volumes: [d:/d]\nvolumes:\n  d:\n    driver_opts: {type: none, o: bind, device: /}\n",
		"external net":   "services:\n  a:\n    image: alpine\nnetworks:\n  other:\n    external: true\n",
		"container_name": "services:\n  a:\n    image: alpine\n    container_name: stolen\n",
		"secrets file":   "services:\n  a:\n    image: alpine\nsecrets:\n  s:\n    file: /etc/shadow\n",
		"not yaml":       "services: [",
	} {
		if _, err := actions.ValidateCompose(client.Context(), content); !errors.Is(err, actions.ErrComposeRejected) {
			t.Errorf("%s: expected rejection, got %v", reason, err)
		}
	}
}

func TestDeployingAComposeServiceRunsUpWithOurOverrideAndOnlyItsOwnEnv(t *testing.T) {
	t.Setenv("PAAS_TEST_PANEL_SECRET", "panel-only")
	client := tests.New(t)
	var override string
	processes := processtest.New(client).
		Respond("docker compose -p paas-validate *", processtest.Result{Output: `{"services":{"web":{"image":"nginx"},"cache":{"image":"redis"}}}`}).
		Respond("docker compose * up *", processtest.AnswerFunc(func(cmd *process.Command) processtest.Answer {
			data, _ := os.ReadFile(filepath.Join(cmd.Dir, "paas.override.json"))
			override = string(data)
			return processtest.Result{}
		}))
	service := client.Create(factories.Service, func(s *models.Service) {
		s.SourceType, s.Image, s.ComposeFile = models.SourceCompose, "", new(goodCompose)
	})
	client.Create(factories.Domain.For("service", service), func(d *models.Domain) {
		d.Host, d.Port, d.ComposeService = "app.example.com", new(int64(80)), new("web")
	})
	client.Create(factories.EnvVar.For("service", service), func(v *models.EnvVar) { v.Key = "DB_PASSWORD"; v.Value.Value = "s3cret" })

	deployment, err := actions.Deploy(client.Context(), &service, nil, "manual")
	if err != nil {
		t.Fatal(err)
	}
	client.Attempt(actions.RunDeployment{DeploymentID: deployment.ID}).AssertSucceeded()
	client.AssertDatabaseHas("deployments", db.Values{"id": deployment.ID, "status": "success"})
	client.AssertDatabaseHas("services", db.Values{"id": service.ID, "status": "running"})

	processes.AssertRanWhere(func(cmd *process.Command) bool {
		if !strings.Contains(cmd.String(), "compose -p "+service.Slug()+" -f compose.yml -f paas.override.json up") {
			return false
		}
		if cmd.InheritEnv || cmd.Env["DB_PASSWORD"] != "s3cret" {
			t.Errorf("expected only the service's env, got inherit=%v env=%v", cmd.InheritEnv, cmd.Env)
		}
		for key := range cmd.Env {
			if key == "PAAS_TEST_PANEL_SECRET" || key == "APP_KEY" || key == "DATABASE_URL" {
				t.Errorf("the panel's %s leaked into compose", key)
			}
		}
		return true
	})
	if !strings.Contains(override, "Host(`app.example.com`)") || !strings.Contains(override, "paas.service="+service.ID.String()) || !strings.Contains(override, `"external":true`) {
		t.Fatalf("expected routing labels in the override, got %s", override)
	}
	if strings.Count(override, "traefik.enable") != 1 {
		t.Fatalf("expected only the web service routed, got %s", override)
	}
}

func TestComposeServicesAndDomainsAreValidatedOnCreate(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))

	client.ActingAs(member.User).Post("/environments/"+environment.ID.String()+"/services", url.Values{
		"name": {"evil"}, "source_type": {"compose"}, "compose_file": {"services:\n  a:\n    image: alpine\n    privileged: true\n"},
	}).AssertInvalid("compose_file")
	client.ActingAs(member.User).Post("/environments/"+environment.ID.String()+"/services", url.Values{
		"name": {"stack"}, "source_type": {"compose"}, "compose_file": {goodCompose},
	}).AssertRedirectContains("/services/")

	service, err := model.Query[models.Service]().WhereEq("name", "stack").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := "/services/" + service.ID.String() + "/domains"
	client.ActingAs(member.User).Get("/services/"+service.ID.String()).AssertProp("composeServices", []any{"cache", "web"})
	client.ActingAs(member.User).Post(path, url.Values{"host": {"stack.example.com"}, "port": {"80"}, "compose_service": {"db"}}).AssertInvalid("compose_service")
	client.ActingAs(member.User).Post(path, url.Values{"host": {"stack.example.com"}, "compose_service": {"web"}}).AssertInvalid("port")
	client.ActingAs(member.User).Post(path, url.Values{"host": {"stack.example.com"}, "port": {"80"}, "compose_service": {"web"}}).AssertRedirect("/services/" + service.ID.String())
	client.AssertDatabaseHas("domains", db.Values{"host": "stack.example.com", "compose_service": "web"})
}

func TestTemplatesCreateAComposeAppWithSecretsAndADomain(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	member := client.Create(factories.Membership)
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))
	if err := models.SetSetting(client.Context(), models.SettingBaseDomain, "apps.example.com"); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(member.User).Post("/environments/"+environment.ID.String()+"/templates", url.Values{"template": {"nope"}, "name": {"x"}}).AssertInvalid("template")
	client.ActingAs(member.User).Post("/environments/"+environment.ID.String()+"/templates", url.Values{"template": {"wordpress"}, "name": {"blog"}}).AssertRedirectContains("/services/")

	service, err := model.Query[models.Service]().WhereEq("name", "blog").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !service.IsCompose() {
		t.Fatalf("expected a compose service, got %q", service.SourceType)
	}
	client.AssertDatabaseHas("env_vars", db.Values{"service_id": service.ID, "key": "DB_PASSWORD", "is_secret": true})
	client.AssertDatabaseHas("domains", db.Values{"service_id": service.ID, "host": service.Slug() + ".apps.example.com", "compose_service": "wordpress", "port": 80})
	queued.AssertPushed(func(job queuetest.Job[actions.RunDeployment]) bool { return true })

	for _, template := range actions.Templates {
		if _, err := actions.ValidateCompose(client.Context(), template.Compose); err != nil {
			t.Errorf("template %s doesn't pass our own policy: %v", template.Slug, err)
		}
	}
}
