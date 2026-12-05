package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/processtest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestCollectingMetricsStoresASamplePerRunningService(t *testing.T) {
	client := tests.New(t)
	service := client.Create(factories.Service.State(factories.Deployed))
	processtest.New(client).
		Respond("docker ps *", processtest.Result{Output: "shop-abc\t" + service.ID.String() + "\n"}).
		Respond("docker stats *", processtest.Result{Output: `{"Name":"shop-abc","CPUPerc":"12.50%","MemUsage":"64MiB / 1GiB","NetIO":"1kB / 2kB","BlockIO":"0B / 0B"}` + "\n"})

	if err := actions.CollectMetrics(client.Context()); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseHas("metric_samples", db.Values{"target_type": "service", "target_id": service.ID.String(), "resolution": "raw", "cpu_pct": 12.5, "mem_bytes": 64 << 20, "mem_limit": 1 << 30, "net_tx": 2000})
	client.AssertDatabaseHas("metric_samples", db.Values{"target_type": "server", "target_id": "local", "resolution": "raw"})
}

func TestDownsamplingAveragesFinishedMinutesAndDropsOldSamples(t *testing.T) {
	client := tests.New(t)
	now := time.Date(2026, 12, 4, 10, 30, 20, 0, time.UTC)
	client.TravelTo(now)
	sample(t, client, "svc", now.Add(-80*time.Second), 10)
	sample(t, client, "svc", now.Add(-70*time.Second), 30)
	sample(t, client, "svc", now.Add(-2*24*time.Hour), 99)

	if err := actions.DownsampleMetrics(client.Context()); err != nil {
		t.Fatal(err)
	}
	if err := actions.DownsampleMetrics(client.Context()); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseHas("metric_samples", db.Values{"target_id": "svc", "resolution": "1m", "ts": now.Truncate(time.Minute).Add(-time.Minute), "cpu_pct": 20.0})
	client.AssertDatabaseCount("metric_samples", 3)
	client.AssertDatabaseMissing("metric_samples", db.Values{"resolution": "raw", "cpu_pct": 99.0})
}

func TestACPUAlertFiresOnceNotifiesAndResolves(t *testing.T) {
	client := tests.New(t)
	hooks := httpclienttest.New(client)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	channel(t, client, member.TeamID, models.ChannelDiscord, models.ChannelConfig{URL: "https://discord.example/hook"})
	rule := models.AlertRule{TeamID: member.TeamID, Name: "Hot CPU", Metric: models.MetricCPU, Threshold: new(80.0), DurationMinutes: 5, CooldownMinutes: 30, Enabled: true}
	if err := model.Create(client.Context(), &rule); err != nil {
		t.Fatal(err)
	}
	now := date.Now(client.Context()).UTC()
	sample(t, client, service.ID.String(), now.Add(-time.Minute), 95)
	sample(t, client, service.ID.String(), now.Add(-2*time.Minute), 90)

	for range 2 {
		if err := actions.EvaluateAlerts(client.Context()); err != nil {
			t.Fatal(err)
		}
	}

	client.AssertDatabaseCount("alerts", 1)
	client.AssertDatabaseHas("alerts", db.Values{"rule_id": rule.ID, "target_id": service.ID.String(), "status": "firing"})
	hooks.AssertSentCount(1)

	client.Travel(10 * time.Minute)
	if err := actions.EvaluateAlerts(client.Context()); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseHas("alerts", db.Values{"rule_id": rule.ID, "status": "resolved"})
	hooks.AssertSentCount(2)
}

func TestAFailedDeploymentNotifiesTheTeam(t *testing.T) {
	client := tests.New(t)
	hooks := httpclienttest.New(client)
	processtest.New(client).Respond("docker pull *", processtest.Result{ExitCode: 1, ErrorOutput: "manifest unknown"})
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	channel(t, client, member.TeamID, models.ChannelSlack, models.ChannelConfig{URL: "https://slack.example/hook"})
	rule := models.AlertRule{TeamID: member.TeamID, Name: "Deploys", Metric: models.MetricDeploymentFailed, Enabled: true}
	if err := model.Create(client.Context(), &rule); err != nil {
		t.Fatal(err)
	}
	deployment := queuedDeployment(t, client.Context(), service.ID, "nginx:alpine")

	client.Attempt(actions.RunDeployment{DeploymentID: deployment.ID}).AssertSucceeded()

	client.AssertDatabaseHas("alerts", db.Values{"rule_id": rule.ID, "target_id": service.ID.String()})
	hooks.AssertSent(func(req *httpclienttest.Request) bool { return req.URL == "https://slack.example/hook" })
}

func TestChannelsAreStoredEncryptedAndOnlyAdminsManageThem(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.Membership)
	developer := client.Create(factories.Membership.State(factories.Role(models.RoleDeveloper)), func(m *models.Membership) { m.TeamID = owner.TeamID })
	form := url.Values{"type": {"telegram"}, "name": {"Ops"}, "bot_token": {"123:secret-token"}, "chat_id": {"42"}}

	client.ActingAs(developer.User).Post("/notification-channels", form).AssertForbidden()
	client.ActingAs(owner.User).Post("/notification-channels", url.Values{"type": {"telegram"}, "name": {"Ops"}}).AssertInvalid("bot_token", "chat_id")
	client.ActingAs(owner.User).Post("/notification-channels", url.Values{"type": {"webhook"}, "name": {"Hook"}, "url": {"http://insecure.example"}}).AssertInvalid("url")
	client.ActingAs(owner.User).Post("/notification-channels", form).AssertRedirect("/notifications")

	stored, err := db.SelectOne[struct {
		Config string `db:"config"`
	}](client.Context(), "select config from notification_channels where name = 'Ops'")
	if err != nil {
		t.Fatal(err)
	}
	if stored.Config == "" || strings.Contains(stored.Config, "secret-token") {
		t.Fatalf("channel config is not encrypted: %q", stored.Config)
	}
	client.ActingAs(owner.User).Get("/notifications").AssertInertia("Notifications/Index").AssertDontSee("secret-token")
}

func TestAlertRulesAreScopedToTheTeam(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.Membership)
	foreign := client.Create(factories.Service)

	client.ActingAs(owner.User).Post("/alert-rules", url.Values{"name": {"CPU"}, "metric": {"cpu"}}).AssertInvalid("threshold")
	client.ActingAs(owner.User).Post("/alert-rules", url.Values{"name": {"CPU"}, "metric": {"cpu"}, "threshold": {"80"}, "duration_minutes": {"5"}, "service_id": {foreign.ID.String()}}).AssertInvalid("service_id")
	client.ActingAs(owner.User).Post("/alert-rules", url.Values{"name": {"CPU"}, "metric": {"cpu"}, "threshold": {"80"}, "duration_minutes": {"5"}}).AssertRedirect("/notifications")

	client.AssertDatabaseHas("alert_rules", db.Values{"team_id": owner.TeamID, "metric": "cpu", "threshold": 80.0})
}

func TestServiceMetricsAreScopedToTheTeam(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	mine := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	theirs := client.Create(factories.Service)
	sample(t, client, mine.ID.String(), date.Now(client.Context()).UTC().Add(-time.Minute), 5)

	client.ActingAs(member.User).Get("/services/"+mine.ID.String()+"/metrics?range=1h").AssertOK().AssertJSONCount("samples", 1)
	client.ActingAs(member.User).Get("/services/" + theirs.ID.String() + "/metrics").AssertNotFound()
}

func sample(t *testing.T, client *laraveltest.Client, target string, ts time.Time, cpu float64) {
	t.Helper()
	s := models.MetricSample{TargetType: "service", TargetID: target, Resolution: models.ResolutionRaw, TS: ts, CPUPct: &cpu}
	if err := model.Create(client.Context(), &s); err != nil {
		t.Fatal(err)
	}
}

func channel(t *testing.T, client *laraveltest.Client, teamID int64, kind models.ChannelType, config models.ChannelConfig) {
	t.Helper()
	c := models.NotificationChannel{TeamID: teamID, Type: kind, Name: string(kind), Config: crypt.NewEncrypted(config), Enabled: true}
	if err := model.Create(client.Context(), &c); err != nil {
		t.Fatal(err)
	}
}
