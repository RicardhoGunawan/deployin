package domains

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type DomainForm struct {
	Host            string  `json:"host" transform:"lowercase"`
	Port            *int64  `json:"port"`
	PathPrefix      string  `json:"path_prefix"`
	InternalPath    string  `json:"internal_path"`
	StripPath       bool    `json:"strip_path"`
	HTTPSEnabled    bool    `json:"https_enabled"`
	CertificateType string  `json:"certificate_type"`
	ComposeService  *string `json:"compose_service"`
	WWWRedirect     bool    `json:"www_redirect"`

	current *models.Domain
}

// Paths go into Traefik labels as they are, so they stay plain URL paths.
func (f *DomainForm) Rules() validation.Rules {
	unique := model.Unique[models.Domain]()
	if f.current != nil {
		unique = unique.Ignore(f.current)
	}

	return validation.For(f,
		rule.Field(&f.Host, rule.Required, rule.Max(253), rule.Regex(models.HostPattern), unique),
		rule.Field(&f.Port, rule.Between(1, 65535)),
		rule.Field(&f.PathPrefix, rule.Max(255), rule.Regex(`^/[A-Za-z0-9._~/-]*$`)),
		rule.Field(&f.InternalPath, rule.Max(255), rule.Regex(`^/[A-Za-z0-9._~/-]*$`)),
		rule.Field(&f.CertificateType, rule.In(models.CertificateLetsEncrypt, models.CertificateNone)),
	)
}

func Store(r *web.Request) *web.Response {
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
	form, err := r.Validate[DomainForm]()
	if err != nil {
		return web.Fail(err)
	}
	if res := prepare(r, &service, &form); res != nil {
		return res
	}

	domain := models.Domain{ServiceID: service.ID}
	form.fill(&domain)
	if err := model.Create(r, &domain); err != nil {
		return web.Fail(err)
	}

	return changed(r, m, &service, "domain.created", domain.Host)
}

func Update(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	domain, err := models.TeamDomains(m.TeamID).With("service").FromRoute(r, "domain")
	if err != nil {
		return web.Fail(err)
	}
	form := DomainForm{current: &domain}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	if res := prepare(r, domain.Service, &form); res != nil {
		return res
	}

	next := domain
	form.fill(&next)
	err = model.Update(r, &domain, db.Values{
		"host": next.Host, "port": next.Port, "path_prefix": next.PathPrefix, "internal_path": next.InternalPath,
		"strip_path": next.StripPath, "https_enabled": next.HTTPSEnabled, "certificate_type": next.CertificateType,
		"compose_service": next.ComposeService, "www_redirect": next.WWWRedirect,
	})
	if err != nil {
		return web.Fail(err)
	}

	return changed(r, m, domain.Service, "domain.updated", domain.Host)
}

// prepare checks what depends on the service and fills the defaults.
func prepare(r *web.Request, service *models.Service, form *DomainForm) *web.Response {
	if service.IsCompose() {
		names, err := composeServiceNames(r, service)
		if err != nil {
			return web.Fail(err)
		}
		if form.ComposeService == nil || !slices.Contains(names, *form.ComposeService) {
			return web.Invalid("compose_service", "Choose which compose service receives the traffic.")
		}
		if form.Port == nil {
			return web.Invalid("port", "Set the port that compose service listens on.")
		}
	} else {
		form.ComposeService = nil
	}
	if form.Port == nil && service.InternalPort == nil {
		return web.Invalid("port", "Set a port here or on the service.")
	}
	form.PathPrefix = cmp.Or(form.PathPrefix, "/")
	form.InternalPath = cmp.Or(form.InternalPath, "/")
	form.CertificateType = cmp.Or(form.CertificateType, models.CertificateLetsEncrypt)
	if form.StripPath && form.PathPrefix == "/" {
		return web.Invalid("strip_path", "Strip path can only be enabled when a path other than '/' is specified.")
	}

	return nil
}

func (f *DomainForm) fill(d *models.Domain) {
	d.Host, d.Port, d.PathPrefix, d.InternalPath = f.Host, f.Port, f.PathPrefix, f.InternalPath
	d.StripPath, d.HTTPSEnabled, d.CertificateType = f.StripPath, f.HTTPSEnabled, f.CertificateType
	d.ComposeService = f.ComposeService
	d.WWWRedirect = f.WWWRedirect && !strings.HasPrefix(f.Host, "www.")
}

func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}

	domain, err := models.TeamDomains(m.TeamID).With("service").FromRoute(r, "domain")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &domain); err != nil {
		return web.Fail(err)
	}

	return changed(r, m, domain.Service, "domain.deleted", domain.Host)
}

func changed(r *web.Request, m *models.Membership, service *models.Service, action, host string) *web.Response {
	if err := model.Update(r, service, db.Values{"needs_redeploy": true}); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, action, actions.Subject{Type: "service", ID: service.ID.String()}, map[string]any{"host": host}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("services.show", "service", service.ID)
}

func composeServiceNames(r *web.Request, service *models.Service) ([]string, error) {
	if service.ComposeFile == nil {
		return nil, nil
	}
	names, err := actions.ValidateCompose(r, *service.ComposeFile)
	if errors.Is(err, actions.ErrComposeRejected) {
		return nil, nil
	}

	return names, err
}
