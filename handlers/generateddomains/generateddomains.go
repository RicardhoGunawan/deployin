package generateddomains

import (
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

var notLabel = regexp.MustCompile(`[^a-z0-9-]+`)

// Show suggests <name>-<random>-<ip>.sslip.io, which resolves to the service's server with no DNS setup, like Dokploy.
// On this server the IP is looked up right away when the scheduler hasn't found it yet.
func Show(r *web.Request) *web.Response {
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

	ip := actions.ServerIP(r, &service)
	if ip == "" && service.ServerID == nil && actions.DetectPublicIP(r) == nil {
		ip = actions.ServerIP(r, &service)
	}
	if ip == "" {
		return web.JSON(map[string]string{"error": "The server's public IP couldn't be found. Set it under Web Server."}).WithStatus(422)
	}

	name := strings.Trim(notLabel.ReplaceAllString(strings.ToLower(service.Name), "-"), "-")
	name = strings.TrimRight(name[:min(len(name), 40)], "-")
	random := make([]byte, 3)
	rand.Read(random)
	ipLabel := strings.NewReplacer(".", "-", ":", "-").Replace(ip)

	return web.JSON(map[string]string{"host": strings.Trim(name+"-"+hex.EncodeToString(random), "-") + "-" + ipLabel + ".sslip.io"})
}
