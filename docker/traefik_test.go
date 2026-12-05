package docker

import (
	"slices"
	"strings"
	"testing"
)

func TestTraefikLabelsRouteHTTPSDomainsWithRedirect(t *testing.T) {
	labels := TraefikLabels("paas-proxy", []Route{
		{Name: "d1", Host: "app.example.com", PathPrefix: "/", Port: 3000, HTTPS: true},
		{Name: "d2", Host: "api.example.com", PathPrefix: "/v1", Port: 8080},
	})

	for _, want := range []string{
		"traefik.enable=true",
		"traefik.docker.network=paas-proxy",
		"traefik.http.routers.d1.rule=Host(`app.example.com`)",
		"traefik.http.routers.d1.entrypoints=websecure",
		"traefik.http.routers.d1.tls.certresolver=letsencrypt",
		"traefik.http.services.d1.loadbalancer.server.port=3000",
		"traefik.http.routers.d1-https.middlewares=d1-https",
		"traefik.http.routers.d2.rule=Host(`api.example.com`) && PathPrefix(`/v1`)",
		"traefik.http.routers.d2.entrypoints=web",
		"traefik.http.services.d2.loadbalancer.server.port=8080",
	} {
		if !slices.Contains(labels, want) {
			t.Errorf("missing label %q in %v", want, labels)
		}
	}
	if slices.Contains(labels, "traefik.http.routers.d2.tls.certresolver=letsencrypt") {
		t.Error("plain HTTP domain must not request a certificate")
	}
}

func TestTraefikLabelsAreEmptyWithoutDomains(t *testing.T) {
	if labels := TraefikLabels("paas-proxy", nil); labels != nil {
		t.Errorf("expected no labels, got %v", labels)
	}
}

func TestWildcardRoutesShareOneDNSCertificate(t *testing.T) {
	labels := strings.Join(TraefikLabels("paas-proxy", []Route{{Name: "a", Host: "app.example.com", Port: 80, HTTPS: true, Wildcard: "example.com"}}), "\n")
	for _, want := range []string{
		"traefik.http.routers.a.tls.certresolver=letsencrypt-dns",
		"traefik.http.routers.a.tls.domains[0].main=example.com",
		"traefik.http.routers.a.tls.domains[0].sans=*.example.com",
	} {
		if !strings.Contains(labels, want) {
			t.Errorf("missing %s in\n%s", want, labels)
		}
	}

	for host, want := range map[string]bool{"app.example.com": true, "a.b.example.com": false, "example.com": false, "app.example.com.evil": false, "appexample.com": false} {
		if got := WildcardCovers("example.com", host); got != want {
			t.Errorf("WildcardCovers(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestWWWRedirectsToTheBareHost(t *testing.T) {
	labels := strings.Join(TraefikLabels("paas-proxy", []Route{{Name: "a", Host: "example.com", Port: 80, HTTPS: true, WWW: true}}), "\n")
	for _, want := range []string{
		"traefik.http.routers.a-www.rule=Host(`www.example.com`)",
		"traefik.http.routers.a-www-tls.tls.certresolver=letsencrypt",
		"traefik.http.middlewares.a-www.redirectregex.replacement=https://${1}",
		"traefik.http.middlewares.a-www.redirectregex.permanent=true",
	} {
		if !strings.Contains(labels, want) {
			t.Errorf("missing %s in\n%s", want, labels)
		}
	}
}

func TestLoginsRunBeforeRedirects(t *testing.T) {
	labels := TraefikLabels("paas-proxy", []Route{{
		Name: "app", Host: "app.example.com", Port: 80, HTTPS: true,
		Users:     []string{"ops:$2y$10$hash"},
		Redirects: []Redirect{{Regex: "^https://app.example.com/old/(.*)", Replacement: "https://app.example.com/new/${1}", Permanent: true}},
	}})
	for _, want := range []string{
		"traefik.http.routers.app.middlewares=app-auth,app-redirect-0",
		"traefik.http.middlewares.app-auth.basicauth.users=ops:$2y$10$hash",
		"traefik.http.middlewares.app-redirect-0.redirectregex.regex=^https://app.example.com/old/(.*)",
		"traefik.http.middlewares.app-redirect-0.redirectregex.permanent=true",
	} {
		if !slices.Contains(labels, want) {
			t.Errorf("missing %s in %v", want, labels)
		}
	}
}

func TestPathsAreStrippedThenPrefixedAndTLSCanSkipTheResolver(t *testing.T) {
	labels := TraefikLabels("paas-proxy", []Route{
		{Name: "d1", Host: "app.example.com", PathPrefix: "/api", StripPath: true, InternalPath: "/v2", Port: 80, HTTPS: true, NoResolver: true},
	})

	for _, want := range []string{
		"traefik.http.middlewares.d1-strip.stripprefix.prefixes=/api",
		"traefik.http.middlewares.d1-prefix.addprefix.prefix=/v2",
		"traefik.http.routers.d1.middlewares=d1-strip,d1-prefix",
		"traefik.http.routers.d1.tls=true",
	} {
		if !slices.Contains(labels, want) {
			t.Errorf("missing label %q in %v", want, labels)
		}
	}
	if slices.ContainsFunc(labels, func(l string) bool { return strings.Contains(l, "certresolver") }) {
		t.Error("certificate provider None must not request a certificate")
	}
}
