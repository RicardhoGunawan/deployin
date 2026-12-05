package feature_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestTheLocalServersPublicIPIsDetectedAndATypedOneWins(t *testing.T) {
	client := tests.New(t)
	lookups := httpclienttest.New(client).
		Respond("api.ipify.org", httpclienttest.FailedConnection()).
		Respond("ifconfig.me/ip", httpclienttest.Text("203.0.113.7\n"))
	ctx := client.Context()

	if err := actions.DetectPublicIP(ctx); err != nil {
		t.Fatal(err)
	}
	if err := actions.DetectPublicIP(ctx); err != nil {
		t.Fatal(err)
	}
	lookups.AssertSentCount(2)

	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	if ip := actions.ServerIP(ctx, &service); ip != "203.0.113.7" {
		t.Fatalf("expected the detected IP, got %q", ip)
	}

	if err := models.SetSetting(ctx, models.SettingPublicIP, "198.51.100.2"); err != nil {
		t.Fatal(err)
	}
	if ip := actions.ServerIP(ctx, &service); ip != "198.51.100.2" {
		t.Fatalf("expected the typed IP to win, got %q", ip)
	}

	client.Travel(7 * time.Hour)
	if err := actions.DetectPublicIP(ctx); err != nil {
		t.Fatal(err)
	}
	lookups.AssertSentCount(4)
}

func TestAPrivateAnswerIsNotTakenAsThePublicIP(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("*", httpclienttest.Text("10.0.0.5"))

	if err := actions.DetectPublicIP(client.Context()); err == nil {
		t.Fatal("expected a private address to be refused")
	}
	if ip, _ := actions.LocalIP(client.Context()); ip != "" {
		t.Fatalf("expected no IP, got %q", ip)
	}
}

func TestGeneratingADomainDetectsTheIPWhenTheSchedulerHasntYet(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("api.ipify.org", httpclienttest.Text("203.0.113.7"))
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))), func(s *models.Service) { s.Name = "My Web" })
	path := "/services/" + service.ID.String() + "/generated-domain"

	res := client.ActingAs(member.User).Get(path).AssertOK()
	if !regexp.MustCompile(`^"?\{"host":"my-web-[0-9a-f]{6}-203-0-113-7\.sslip\.io"\}`).MatchString(strings.TrimSpace(res.Body)) {
		t.Fatalf("unexpected generated domain %s", res.Body)
	}

	viewer := client.Create(factories.Membership.State(factories.Role(models.RoleViewer)), func(m *models.Membership) { m.TeamID = member.TeamID })
	client.ActingAs(viewer.User).Get(path).AssertForbidden()
}
