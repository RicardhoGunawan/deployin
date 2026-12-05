package servers

import (
	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/remote"
	"app/services"
)

type NewServer struct {
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     int64  `json:"port"`
	Username string `json:"username"`
}

func (f *NewServer) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(60)),
		rule.Field(&f.Host, rule.Required, rule.Max(255), rule.Regex(models.HostPatternSSH)),
		rule.Field(&f.Port, rule.Required, rule.Between(1, 65535)),
		rule.Field(&f.Username, rule.Required, rule.Max(32), rule.Regex(models.UsernamePattern)),
	)
}

func Index(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	servers, err := models.TeamServers(m.TeamID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Servers/Index", inertia.Props{"servers": servers, "canManage": m.CanManage()})
}

// Store adds a server with a fresh key pair; the user puts the public key in the server's authorized_keys.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[NewServer]()
	if err != nil {
		return web.Fail(err)
	}

	private, public, err := remote.GenerateKey()
	if err != nil {
		return web.Fail(err)
	}

	server := models.Server{
		TeamID: m.TeamID, Name: form.Name, Host: form.Host, Port: form.Port, Username: form.Username,
		PrivateKey: crypt.NewEncrypted(private), PublicKey: public,
	}
	if err := model.Create(r, &server); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "server.created", subject(&server), map[string]any{"host": server.Host}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("servers.show", "server", server.ID)
}

func Show(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	server, err := models.TeamServers(m.TeamID).FromRoute(r, "server")
	if err != nil {
		return web.Fail(err)
	}

	services, err := models.TeamServices(m.TeamID).WhereEq("server_id", server.ID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Servers/Show", inertia.Props{"server": server, "services": services, "canManage": m.CanManage()})
}

// Destroy forgets a server that no service runs on; its containers are left alone.
func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}

	server, err := models.TeamServers(m.TeamID).FromRoute(r, "server")
	if err != nil {
		return web.Fail(err)
	}

	inUse, err := model.Query[models.Service]().WhereEq("server_id", server.ID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if inUse {
		return web.Invalid("server", "Delete or move the services on this server first.")
	}

	services.From(r).Tunnels.Close(server.ID.String())
	if err := model.Delete(r, &server); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "server.deleted", subject(&server), map[string]any{"host": server.Host}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("servers.index")
}

func subject(s *models.Server) actions.Subject {
	return actions.Subject{Type: "server", ID: s.ID.String()}
}
