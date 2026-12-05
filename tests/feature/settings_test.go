package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/process"
	"go.laravel.com/processtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestOnlyThePlatformOwnerChangesSettingsAndTheDNSTokenIsEncrypted(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.Membership)
	other := client.Create(factories.Membership)

	client.ActingAs(other.User).Get("/settings").AssertForbidden()
	client.ActingAs(owner.User).Get("/settings").AssertOK().AssertProp("hasCloudflareToken", false)

	client.ActingAs(owner.User).Put("/settings", url.Values{"base_domain": {"Apps.Example.com"}, "acme_email": {"ops@example.com"}, "cloudflare_token": {"cf-Token_123"}}).
		AssertRedirect("/settings")
	client.AssertDatabaseHas("settings", db.Values{"key": "base_domain", "value": "apps.example.com"})
	client.AssertDatabaseMissing("settings", db.Values{"key": "cloudflare_dns_token", "value": "cf-Token_123"})
	if token, err := models.SecretSetting(client.Context(), models.SettingCloudflareToken); err != nil || token != "cf-Token_123" {
		t.Fatalf("expected the stored token to decrypt, got %q (%v)", token, err)
	}
	client.ActingAs(owner.User).Get("/settings").AssertProp("hasCloudflareToken", true).AssertDontSee("cf-Token_123")

	// Saving without a token keeps it; the proxy then gets it by name only.
	client.ActingAs(owner.User).Put("/settings", url.Values{"base_domain": {"apps.example.com"}, "acme_email": {"ops@example.com"}}).AssertRedirect("/settings")
	processes := processtest.New(client)
	client.ActingAs(owner.User).Post("/proxy", nil).AssertRedirect("/settings")
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		line := strings.Join(cmd.Args, " ")
		if !strings.Contains(line, "traefik:v3.3") {
			return false
		}
		if strings.Contains(line, "cf-Token_123") || cmd.Env["CF_DNS_API_TOKEN"] != "cf-Token_123" {
			t.Errorf("the token must reach Traefik through the environment only: %s", line)
		}
		return strings.Contains(line, "-e CF_DNS_API_TOKEN") && strings.Contains(line, "dnschallenge.provider=cloudflare")
	})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "platform.proxy_restarted"})
}
