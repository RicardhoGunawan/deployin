package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestAddingAServerGeneratesAnEncryptedKeyPair(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.Membership)
	developer := client.Create(factories.Membership.State(factories.Role(models.RoleDeveloper)), func(m *models.Membership) { m.TeamID = owner.TeamID })
	form := url.Values{"name": {"edge"}, "host": {"203.0.113.10"}, "port": {"22"}, "username": {"root"}}

	client.ActingAs(developer.User).Post("/servers", form).AssertForbidden()
	client.ActingAs(owner.User).Post("/servers", url.Values{"name": {"x"}, "host": {"-oProxyCommand=sh"}, "port": {"22"}, "username": {"root"}}).AssertInvalid("host")
	client.ActingAs(owner.User).Post("/servers", url.Values{"name": {"x"}, "host": {"a.example"}, "port": {"22"}, "username": {"root;rm"}}).AssertInvalid("username")
	client.ActingAs(owner.User).Post("/servers", form).AssertRedirectContains("/servers/")

	server, err := models.TeamServers(owner.TeamID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(server.PublicKey, "ssh-ed25519 ") || !strings.Contains(server.PrivateKey.Value, "OPENSSH PRIVATE KEY") {
		t.Fatalf("expected an ed25519 key pair, got %q", server.PublicKey)
	}
	stored, err := db.SelectOne[struct {
		PrivateKey string `db:"private_key"`
	}](client.Context(), "select private_key from servers where id = ?", server.ID)
	if err != nil || strings.Contains(stored.PrivateKey, "PRIVATE KEY") {
		t.Fatalf("expected the private key encrypted at rest (%v)", err)
	}
	client.ActingAs(developer.User).Get("/servers/" + server.ID.String()).AssertOK().AssertDontSee("PRIVATE KEY")
}

func TestServersBelongToTheirTeam(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	foreign := client.Create(factories.Server)
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))

	client.ActingAs(member.User).Get("/servers/" + foreign.ID.String()).AssertNotFound()
	client.ActingAs(member.User).Get("/servers/" + foreign.ID.String() + "/metrics").AssertNotFound()
	client.ActingAs(member.User).Post("/environments/"+environment.ID.String()+"/services", url.Values{
		"name": {"web"}, "source_type": {"image"}, "image": {"nginx"}, "server_id": {foreign.ID.String()},
	}).AssertInvalid("server_id")
	client.ActingAs(member.User).Post("/environments/"+environment.ID.String()+"/databases", url.Values{
		"name": {"db"}, "engine": {"redis"}, "server_id": {foreign.ID.String()},
	}).AssertInvalid("server_id")
}

func TestAServerInUseCannotBeDeletedAndServicesWaitForItToBeReady(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	server := client.Create(factories.Server, func(s *models.Server) { s.TeamID = member.TeamID })
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))), func(s *models.Service) {
		s.ServerID = &server.ID
	})

	client.ActingAs(member.User).Delete("/servers/" + server.ID.String()).AssertInvalid("server")
	if _, err := actions.EngineFor(client.Context(), &service); err != actions.ErrServerNotReady {
		t.Fatalf("expected ErrServerNotReady, got %v", err)
	}
}

func TestValidatingAnUnreachableServerRecordsTheError(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	server := client.Create(factories.Server, func(s *models.Server) { s.TeamID = member.TeamID; s.Host = "127.0.0.1"; s.Port = 1 })

	client.ActingAs(member.User).Post("/servers/"+server.ID.String()+"/validation", nil).AssertInvalid("server")

	client.AssertDatabaseHas("servers", db.Values{"id": server.ID, "status": "unreachable"})
	client.ActingAs(member.User).Post("/servers/"+server.ID.String()+"/bootstrap", nil).AssertInvalid("server")
}

func TestAServerThatStopsAnsweringRaisesTheOfflineAlert(t *testing.T) {
	client := tests.New(t)
	hooks := httpclienttest.New(client)
	member := client.Create(factories.Membership)
	client.Create(factories.Server, func(s *models.Server) {
		s.TeamID = member.TeamID
		s.Status = models.ServerReady
		s.LastSeenAt = new(date.Now(client.Context()).Add(-10 * time.Minute))
	})
	channel(t, client, member.TeamID, models.ChannelWebhook, models.ChannelConfig{URL: "https://hooks.example/alerts"})
	rule := models.AlertRule{TeamID: member.TeamID, Name: "Offline", Metric: models.MetricServerOffline, DurationMinutes: 5, CooldownMinutes: 30, Enabled: true}
	if err := model.Create(client.Context(), &rule); err != nil {
		t.Fatal(err)
	}

	if err := actions.EvaluateAlerts(client.Context()); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseHas("alerts", db.Values{"rule_id": rule.ID, "status": "firing"})
	hooks.AssertSentCount(1)
}
