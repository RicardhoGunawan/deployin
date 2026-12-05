package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestWWWRedirectIsStoredOnlyForABareHost(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	path := "/services/" + service.ID.String() + "/domains"

	client.ActingAs(member.User).Post(path, url.Values{"host": {"example.com"}, "www_redirect": {"1"}}).AssertRedirect("/services/" + service.ID.String())
	client.ActingAs(member.User).Post(path, url.Values{"host": {"www.example.org"}, "www_redirect": {"1"}}).AssertRedirect("/services/" + service.ID.String())

	client.AssertDatabaseHas("domains", db.Values{"host": "example.com", "www_redirect": true})
	client.AssertDatabaseHas("domains", db.Values{"host": "www.example.org", "www_redirect": false})
}

func TestDNSCheckComparesWithThePublicIPAndStaysInTheTeam(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	outsider := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	domain := client.Create(factories.Domain.For("service", service), func(d *models.Domain) { d.Host = "localhost" })
	path := "/domains/" + domain.ID.String() + "/dns"

	client.ActingAs(outsider.User).GetJSON(path).AssertNotFound()

	check := client.ActingAs(member.User).GetJSON(path).AssertOK().JSON[map[string]any]()
	if check["ok"] != false {
		t.Fatalf("without a public IP setting nothing can match: %v", check)
	}

	if err := models.SetSetting(client.Context(), models.SettingPublicIP, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	check = client.ActingAs(member.User).GetJSON(path).AssertOK().JSON[map[string]any]()
	if check["ok"] != true {
		t.Fatalf("localhost resolves to the configured public IP: %v", check)
	}
}

func TestPublicIPSettingMustBeAnIP(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.Membership)
	values := url.Values{"acme_email": {"ops@example.com"}, "public_ip": {"not-an-ip"}}

	client.ActingAs(owner.User).Put("/settings", values).AssertInvalid("public_ip")

	values.Set("public_ip", "203.0.113.10")
	client.ActingAs(owner.User).Put("/settings", values).AssertRedirect("/settings")
	client.AssertDatabaseHas("settings", db.Values{"key": "public_ip", "value": "203.0.113.10"})
}

func TestDomainsAreEditedWithPathAndCertificateOptions(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	domain := client.Create(factories.Domain, func(d *models.Domain) { d.ServiceID = service.ID })
	taken := client.Create(factories.Domain)
	path := "/domains/" + domain.ID.String()
	as := client.ActingAs(member.User)

	as.Put(path, url.Values{"host": {taken.Host}}).AssertInvalid("host")
	as.Put(path, url.Values{"host": {domain.Host}, "strip_path": {"1"}}).AssertInvalid("strip_path")
	as.Put(path, url.Values{"host": {domain.Host}, "internal_path": {"/v1 && Host(`x`)"}}).AssertInvalid("internal_path")
	as.Put(path, url.Values{"host": {domain.Host}, "certificate_type": {"custom"}}).AssertInvalid("certificate_type")
	as.Put(path, url.Values{
		"host": {domain.Host}, "path_prefix": {"/api"}, "strip_path": {"1"}, "internal_path": {"/v2"},
		"https_enabled": {"1"}, "certificate_type": {"none"},
	}).AssertRedirect("/services/" + service.ID.String())

	client.AssertDatabaseHas("domains", db.Values{
		"id": domain.ID, "path_prefix": "/api", "strip_path": true, "internal_path": "/v2", "certificate_type": "none",
	})
	client.AssertDatabaseHas("services", db.Values{"id": service.ID, "needs_redeploy": true})

	viewer := client.Create(factories.Membership.State(factories.Role(models.RoleViewer)), func(m *models.Membership) { m.TeamID = member.TeamID })
	client.ActingAs(viewer.User).Put(path, url.Values{"host": {domain.Host}}).AssertForbidden()
	outsider := client.Create(factories.Membership)
	client.ActingAs(outsider.User).Put(path, url.Values{"host": {domain.Host}}).AssertNotFound()
}
