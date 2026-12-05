package docker

import (
	"fmt"
	"strconv"
	"strings"
)

type Route struct {
	Name       string
	Host       string
	PathPrefix string
	Port       int64
	HTTPS      bool
	// Wildcard is the base domain whose *.base certificate covers Host, issued through the DNS challenge; empty means
	// a certificate for Host alone through the HTTP challenge.
	Wildcard string
	// StripPath removes PathPrefix before forwarding, and InternalPath (when not "/") is then put in front.
	StripPath    bool
	InternalPath string
	// NoResolver serves TLS without requesting a certificate, with whatever Traefik already has.
	NoResolver bool
	// WWW also answers www.Host, with a permanent redirect to Host.
	WWW bool
	// Redirects and Users (htpasswd lines, user:bcrypt-hash) apply to every request the route serves.
	Redirects []Redirect
	Users     []string
}

type Redirect struct {
	Regex       string
	Replacement string
	Permanent   bool
}

// middlewares defines the route's redirect and basic-auth middlewares and returns their names in the order Traefik
// should run them: logins first, so a redirect never leaks what's behind it.
func (route Route) middlewares() (names []string, labels []string) {
	if len(route.Users) > 0 {
		name := route.Name + "-auth"
		names = append(names, name)
		labels = append(labels, "traefik.http.middlewares."+name+".basicauth.users="+strings.Join(route.Users, ","))
	}
	for i, redirect := range route.Redirects {
		name := route.Name + "-redirect-" + strconv.Itoa(i)
		prefix := "traefik.http.middlewares." + name + ".redirectregex."
		names = append(names, name)
		labels = append(labels,
			prefix+"regex="+redirect.Regex,
			prefix+"replacement="+redirect.Replacement,
			prefix+"permanent="+strconv.FormatBool(redirect.Permanent),
		)
	}

	if route.StripPath && route.PathPrefix != "" && route.PathPrefix != "/" {
		name := route.Name + "-strip"
		names = append(names, name)
		labels = append(labels, "traefik.http.middlewares."+name+".stripprefix.prefixes="+route.PathPrefix)
	}
	if route.InternalPath != "" && route.InternalPath != "/" {
		name := route.Name + "-prefix"
		names = append(names, name)
		labels = append(labels, "traefik.http.middlewares."+name+".addprefix.prefix="+route.InternalPath)
	}

	return names, labels
}

// WildcardCovers reports whether a *.base certificate covers host: exactly one label under base.
func WildcardCovers(base, host string) bool {
	label, ok := strings.CutSuffix(host, "."+base)
	return base != "" && ok && label != "" && !strings.Contains(label, ".")
}

// TraefikLabels routes each domain to the container, with a Let's Encrypt certificate and an HTTP→HTTPS redirect when HTTPS is on.
func TraefikLabels(network string, routes []Route) []string {
	if len(routes) == 0 {
		return nil
	}

	labels := []string{"traefik.enable=true", "traefik.docker.network=" + network}

	for _, route := range routes {
		rule := fmt.Sprintf("Host(`%s`)", route.Host)
		if route.PathPrefix != "" && route.PathPrefix != "/" {
			rule += fmt.Sprintf(" && PathPrefix(`%s`)", route.PathPrefix)
		}

		router := "traefik.http.routers." + route.Name
		labels = append(labels,
			"traefik.http.services."+route.Name+".loadbalancer.server.port="+strconv.FormatInt(route.Port, 10),
			router+".rule="+rule,
			router+".service="+route.Name,
		)
		if names, defined := route.middlewares(); len(names) > 0 {
			labels = append(labels, defined...)
			labels = append(labels, router+".middlewares="+strings.Join(names, ","))
		}

		if !route.HTTPS {
			labels = append(labels, router+".entrypoints=web")

			continue
		}

		redirect := route.Name + "-https"
		if route.NoResolver {
			labels = append(labels, router+".tls=true")
		} else if route.Wildcard != "" {
			labels = append(labels,
				router+".tls.certresolver="+DNSResolver,
				router+".tls.domains[0].main="+route.Wildcard,
				router+".tls.domains[0].sans=*."+route.Wildcard,
			)
		} else {
			labels = append(labels, router+".tls.certresolver=letsencrypt")
		}
		labels = append(labels,
			router+".entrypoints=websecure",
			"traefik.http.middlewares."+redirect+".redirectscheme.scheme=https",
			"traefik.http.routers."+redirect+".rule="+rule,
			"traefik.http.routers."+redirect+".entrypoints=web",
			"traefik.http.routers."+redirect+".middlewares="+redirect,
			"traefik.http.routers."+redirect+".service="+route.Name,
		)
	}

	for _, route := range routes {
		if route.WWW {
			labels = append(labels, wwwRedirect(route)...)
		}
	}

	return labels
}

// wwwRedirect sends www.<host> to <host>, keeping the path, over HTTP and (with HTTPS on) HTTPS.
func wwwRedirect(route Route) []string {
	name := route.Name + "-www"
	scheme := "http"
	if route.HTTPS {
		scheme = "https"
	}
	labels := []string{
		"traefik.http.middlewares." + name + ".redirectregex.regex=^https?://www\\.(.*)",
		"traefik.http.middlewares." + name + ".redirectregex.replacement=" + scheme + "://${1}",
		"traefik.http.middlewares." + name + ".redirectregex.permanent=true",
	}
	for _, entry := range []struct{ suffix, entrypoint string }{{"", "web"}, {"-tls", "websecure"}} {
		if entry.entrypoint == "websecure" && !route.HTTPS {
			continue
		}
		router := "traefik.http.routers." + name + entry.suffix
		labels = append(labels,
			router+".rule=Host(`www."+route.Host+"`)",
			router+".entrypoints="+entry.entrypoint,
			router+".middlewares="+name,
			router+".service="+route.Name,
		)
		if entry.entrypoint == "websecure" {
			labels = append(labels, router+".tls.certresolver=letsencrypt")
		}
	}

	return labels
}
