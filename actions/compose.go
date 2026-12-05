package actions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"app/docker"
	"app/models"
	"app/services"
)

// Compose files run on a shared host, so only fields that can't reach outside the project's containers are allowed:
// no host paths, host namespaces, privileges, devices, external networks, other files, or proxy labels.
var (
	allowedTopLevel = set("services", "volumes", "networks")
	allowedService  = set("image", "command", "entrypoint", "environment", "ports", "expose", "volumes", "depends_on",
		"restart", "healthcheck", "labels", "working_dir", "user", "networks", "deploy", "stop_grace_period",
		"stop_signal", "tmpfs", "init", "tty", "stdin_open", "hostname", "read_only", "shm_size", "mem_limit",
		"mem_reservation", "cpus", "platform", "pull_policy", "extra_hosts", "dns", "scale")
	allowedDeploy      = set("resources", "replicas", "restart_policy")
	allowedVolumeTypes = set("volume", "tmpfs")
	reservedLabels     = []string{"traefik.", "paas.", "com.docker."}

	// docker compose config reads included and extended files from the host before we can look at them.
	fileKeys = regexp.MustCompile(`(?m)(^|[\s{,])["']?(include|extends|env_file)["']?\s*:`)
)

var ErrComposeRejected = errors.New("compose file rejected")

// ValidateCompose returns the file's service names, or why the file can't run here.
func ValidateCompose(ctx context.Context, content string) ([]string, error) {
	if match := fileKeys.FindStringSubmatch(content); match != nil {
		return nil, fmt.Errorf("%w: %q isn't allowed; put everything in this one file and use environment variables", ErrComposeRejected, match[2])
	}

	if err := os.MkdirAll(services.From(ctx).BuildDir, 0o700); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(services.From(ctx).BuildDir, "compose-check-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "compose.yml"), []byte(content), 0o600); err != nil {
		return nil, err
	}

	output, err := services.From(ctx).Docker.ComposeConfig(ctx, dir, "compose.yml")
	if err != nil {
		return nil, fmt.Errorf("%w: the file isn't valid compose YAML", ErrComposeRejected)
	}

	var config map[string]any
	if err := json.Unmarshal(output, &config); err != nil {
		return nil, err
	}

	return checkCompose(config)
}

func checkCompose(config map[string]any) ([]string, error) {
	reject := func(format string, args ...any) ([]string, error) {
		return nil, fmt.Errorf("%w: "+format, append([]any{ErrComposeRejected}, args...)...)
	}

	for key := range config {
		if !allowedTopLevel[key] && !strings.HasPrefix(key, "x-") {
			return reject("top-level %q isn't allowed", key)
		}
	}
	for _, section := range []string{"volumes", "networks"} {
		entries, _ := config[section].(map[string]any)
		for name, value := range entries {
			if options, _ := value.(map[string]any); len(options) > 0 {
				return reject("%s %q can't set options (%s); declare it with no settings", section, name, strings.Join(slices.Sorted(maps.Keys(options)), ", "))
			}
		}
	}

	servicesConfig, _ := config["services"].(map[string]any)
	if len(servicesConfig) == 0 {
		return reject("it defines no services")
	}

	names := slices.Sorted(maps.Keys(servicesConfig))
	for _, name := range names {
		svc, _ := servicesConfig[name].(map[string]any)
		for key := range svc {
			if !allowedService[key] && !strings.HasPrefix(key, "x-") {
				return reject("service %q can't use %q", name, key)
			}
		}
		if image, _ := svc["image"].(string); image == "" {
			return reject("service %q needs an image (building from source isn't supported in compose services)", name)
		}

		volumes, _ := svc["volumes"].([]any)
		for _, v := range volumes {
			volume, _ := v.(map[string]any)
			if kind, _ := volume["type"].(string); !allowedVolumeTypes[kind] {
				return reject("service %q mounts a %q volume; only named volumes and tmpfs are allowed", name, kind)
			}
		}

		if deploy, ok := svc["deploy"].(map[string]any); ok {
			for key := range deploy {
				if !allowedDeploy[key] {
					return reject("service %q can't set deploy.%s", name, key)
				}
			}
		}

		for _, label := range labelKeys(svc["labels"]) {
			for _, prefix := range reservedLabels {
				if strings.HasPrefix(strings.ToLower(label), prefix) {
					return reject("service %q can't set %q labels; add domains on the Domains tab", name, prefix)
				}
			}
		}
	}

	return names, nil
}

func labelKeys(labels any) []string {
	switch l := labels.(type) {
	case map[string]any:
		return slices.Collect(maps.Keys(l))
	case []any:
		keys := make([]string, 0, len(l))
		for _, item := range l {
			text, _ := item.(string)
			key, _, _ := strings.Cut(text, "=")
			keys = append(keys, key)
		}

		return keys
	}

	return nil
}

func set(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, item := range items {
		m[item] = true
	}

	return m
}

// composeOverride adds our labels to every service, and the proxy network and router labels to services with a domain.
func composeOverride(svc *models.Service, deployment *models.Deployment, names []string, network, wildcard string) ([]byte, error) {
	routes := map[string][]docker.Route{}
	redirects, users := routeGuards(svc)
	for _, domain := range svc.Domains {
		if domain.ComposeService == nil || domain.Port == nil || !slices.Contains(names, *domain.ComposeService) {
			continue
		}
		routes[*domain.ComposeService] = append(routes[*domain.ComposeService], docker.Route{
			Name:         "d" + strings.ReplaceAll(domain.ID.String(), "-", ""),
			Host:         domain.Host,
			PathPrefix:   domain.PathPrefix,
			Port:         *domain.Port,
			HTTPS:        domain.HTTPSEnabled,
			Wildcard:     coveredBy(wildcard, domain.Host),
			StripPath:    domain.StripPath,
			InternalPath: domain.InternalPath,
			NoResolver:   domain.CertificateType == models.CertificateNone,
			WWW:          domain.WWWRedirect,
			Redirects:    redirects,
			Users:        users,
		})
	}

	// Every compose service joins the environment's network as <service>-<compose service>, so the environment's
	// other services can reach it; only routed ones join the proxy network.
	servicesOverride := map[string]any{}
	for _, name := range names {
		labels := []string{docker.Managed, ServiceLabel(svc), "paas.deployment=" + deployment.ID.String()}
		networks := map[string]any{
			"default":  map[string]any{},
			"paas-env": map[string]any{"aliases": []string{svc.Hostname() + "-" + name}},
		}
		if r, ok := routes[name]; ok {
			// Compose would read ${1} in a redirect's replacement as a variable; $$ keeps it literal.
			for _, label := range docker.TraefikLabels(network, r) {
				labels = append(labels, strings.ReplaceAll(label, "$", "$$"))
			}
			networks["paas-proxy"] = map[string]any{}
		}
		servicesOverride[name] = map[string]any{"labels": labels, "networks": networks}
	}

	return json.Marshal(map[string]any{
		"services": servicesOverride,
		"networks": map[string]any{
			"paas-proxy": map[string]any{"external": true, "name": network},
			"paas-env":   map[string]any{"external": true, "name": svc.NetworkName()},
		},
	})
}
