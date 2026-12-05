// Package docker drives the Docker Engine through the docker CLI, so every call is a plain
// argument list (never a shell string) that tests can fake with processtest.
package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/process"
)

const archiveImage = "alpine:3.22"

type Engine struct {
	Network string
	// Host is the DOCKER_HOST to use, such as unix:///tmp/paas-ssh-1.sock; empty means the local daemon.
	Host string
}

type Container struct {
	Name          string
	Image         string
	Labels        []string
	EnvFile       string
	Command       []string
	RestartPolicy string
	CPUs          *float64
	MemoryMB      *int64
	Networks      []Network
	Volumes       []string // name:/path
}

// Network attaches a container to a network under extra DNS names.
type Network struct {
	Name    string
	Aliases []string
}

type Stats struct {
	CPUPercent string `json:"cpu"`
	MemUsage   string `json:"memory"`
	MemPercent string `json:"memory_percent"`
	NetIO      string `json:"network"`
	BlockIO    string `json:"block"`
}

const Managed = "paas.managed=true"

// EnsureNetwork creates the proxy network, or the named networks, when they don't exist yet.
func (e Engine) EnsureNetwork(ctx context.Context, names ...string) error {
	if len(names) == 0 {
		names = []string{e.Network}
	}
	for _, name := range names {
		if res, err := e.docker().Run(ctx, "docker", "network", "inspect", name); err == nil && res.Successful() {
			continue
		}
		if _, err := e.docker().EnsureSuccessful().Run(ctx, "docker", "network", "create", "--label", Managed, name); err != nil {
			return err
		}
	}

	return nil
}

func (e Engine) Pull(ctx context.Context, image string, out io.Writer) error {
	_, err := e.docker().Stdout(out).Stderr(out).Quietly().Timeout(15*time.Minute).IdleTimeout(5*time.Minute).
		EnsureSuccessful().Run(ctx, "docker", "pull", image)

	return err
}

func (e Engine) Run(ctx context.Context, c Container) error {
	args := []string{"run", "-d", "--name", c.Name, "--label", Managed, "--restart", c.RestartPolicy}
	for _, network := range c.Networks {
		spec := "name=" + network.Name
		for _, alias := range network.Aliases {
			spec += ",alias=" + alias
		}
		args = append(args, "--network", spec)
	}
	for _, label := range c.Labels {
		args = append(args, "--label", label)
	}
	if c.EnvFile != "" {
		args = append(args, "--env-file", c.EnvFile)
	}
	for _, volume := range c.Volumes {
		args = append(args, "--volume", volume)
	}
	if c.CPUs != nil {
		args = append(args, "--cpus", strconv.FormatFloat(*c.CPUs, 'f', -1, 64))
	}
	if c.MemoryMB != nil {
		args = append(args, "--memory", strconv.FormatInt(*c.MemoryMB, 10)+"m")
	}
	args = append(args, c.Image)
	args = append(args, c.Command...)

	_, err := e.docker().EnsureSuccessful().Run(ctx, "docker", args...)

	return err
}

type Build struct {
	Context    string
	Dockerfile string
	Tag        string
	Labels     []string
	Args       map[string]string
}

// Build passes each build arg by name only, so docker reads its value from the environment and secrets stay off the command line...
func (e Engine) Build(ctx context.Context, b Build, out io.Writer) error {
	runner := e.docker().Stdout(out).Stderr(out).Quietly().Timeout(30 * time.Minute).IdleTimeout(10 * time.Minute).EnsureSuccessful()

	args := []string{"build", "--tag", b.Tag, "--file", b.Dockerfile}
	for _, label := range b.Labels {
		args = append(args, "--label", label)
	}
	for key, value := range b.Args {
		args = append(args, "--build-arg", key)
		runner = runner.Env(key, value)
	}
	args = append(args, b.Context)

	_, err := runner.Run(ctx, "docker", args...)

	return err
}

// RunOnce runs a command in a throwaway container of the image, such as database migrations before a deploy.
func (e Engine) RunOnce(ctx context.Context, network, image, envFile string, command []string, out io.Writer) error {
	args := append([]string{"run", "--rm", "--network", network, "--label", Managed, "--env-file", envFile, image}, command...)
	_, err := e.docker().Stdout(out).Stderr(out).Quietly().Timeout(15*time.Minute).EnsureSuccessful().Run(ctx, "docker", args...)

	return err
}

func (e Engine) Exec(ctx context.Context, container string, command []string, out io.Writer) error {
	args := append([]string{"exec", container}, command...)
	_, err := e.docker().Stdout(out).Stderr(out).Quietly().Timeout(15*time.Minute).EnsureSuccessful().Run(ctx, "docker", args...)

	return err
}

// Dump writes the command's standard output, such as a database export, to w; its error output only goes into the error.
func (e Engine) Dump(ctx context.Context, container string, command []string, w io.Writer) error {
	var stderr bytes.Buffer
	_, err := e.docker().Stdout(w).Stderr(&stderr).Quietly().EnsureSuccessful().Timeout(2*time.Hour).IdleTimeout(30*time.Minute).
		Run(ctx, "docker", append([]string{"exec", container}, command...)...)
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}

	return nil
}

// ArchiveVolume writes a gzipped tar of a named volume, mounted read-only into a throwaway container, to w.
func (e Engine) ArchiveVolume(ctx context.Context, volume string, w io.Writer) error {
	var stderr bytes.Buffer
	_, err := e.docker().Stdout(w).Stderr(&stderr).Quietly().EnsureSuccessful().Timeout(2*time.Hour).IdleTimeout(30*time.Minute).
		Run(ctx, "docker", "run", "--rm", "--label", Managed, "--volume", volume+":/volume:ro", archiveImage, "tar", "-czf", "-", "-C", "/volume", ".")
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}

	return nil
}

func (e Engine) CopyTo(ctx context.Context, src, container, dst string) error {
	_, err := e.docker().EnsureSuccessful().Timeout(time.Hour).Run(ctx, "docker", "cp", src, container+":"+dst)

	return err
}

// RemoveNetwork deletes a network that may not exist; Docker refuses while a container still uses it.
func (e Engine) RemoveNetwork(ctx context.Context, name string) error {
	res, err := e.docker().Run(ctx, "docker", "network", "rm", name)
	if err != nil || res.Successful() || strings.Contains(res.ErrorOutput, "not found") {
		return err
	}

	return fmt.Errorf("removing network %s: %s", name, strings.TrimSpace(res.ErrorOutput))
}

// RemoveVolume deletes a volume and its data for good; callers must have the user's explicit confirmation.
func (e Engine) RemoveVolume(ctx context.Context, name string) error {
	_, err := e.docker().EnsureSuccessful().Run(ctx, "docker", "volume", "rm", name)

	return err
}

const curlImage = "curlimages/curl:8.11.1"

// CheckHTTP requests the path from a throwaway container on the given network, so it works without publishing a port.
func (e Engine) CheckHTTP(ctx context.Context, network, container string, port int64, path string) error {
	url := "http://" + container + ":" + strconv.FormatInt(port, 10) + path
	_, err := e.docker().EnsureSuccessful().Run(ctx, "docker", "run", "--rm", "--network", network, curlImage,
		"--fail", "--silent", "--show-error", "--output", "/dev/null", "--max-time", "5", url)

	return err
}

// Images lists the tags of the images that carry the label, newest first.
func (e Engine) Images(ctx context.Context, label string) ([]string, error) {
	res, err := e.docker().EnsureSuccessful().Run(ctx, "docker", "images", "--filter", "label="+label, "--format", "{{.Repository}}:{{.Tag}}")
	if err != nil {
		return nil, err
	}

	return strings.Fields(res.Output), nil
}

func (e Engine) RemoveImages(ctx context.Context, tags ...string) error {
	if len(tags) == 0 {
		return nil
	}

	_, err := e.docker().EnsureSuccessful().Run(ctx, "docker", append([]string{"rmi"}, tags...)...)

	return err
}

// State returns the container's status (running, exited, ...) and its health, which is empty without a healthcheck.
func (e Engine) State(ctx context.Context, name string) (status, health string, err error) {
	res, err := e.docker().EnsureSuccessful().Run(ctx, "docker", "inspect", "-f",
		"{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}", name)
	if err != nil {
		return "", "", err
	}

	status, health, _ = strings.Cut(strings.TrimSpace(res.Output), " ")

	return status, health, nil
}

func (e Engine) Start(ctx context.Context, name string) error { return e.simple(ctx, "start", name) }
func (e Engine) Stop(ctx context.Context, name string) error  { return e.simple(ctx, "stop", name) }
func (e Engine) Restart(ctx context.Context, name string) error {
	return e.simple(ctx, "restart", name)
}

func (e Engine) Remove(ctx context.Context, names ...string) error {
	if len(names) == 0 {
		return nil
	}

	_, err := e.docker().EnsureSuccessful().Run(ctx, "docker", append([]string{"rm", "-f"}, names...)...)

	return err
}

// Containers lists the names of the containers that carry the label, such as paas.service=<id>.
func (e Engine) Containers(ctx context.Context, label string) ([]string, error) {
	res, err := e.docker().EnsureSuccessful().Run(ctx, "docker", "ps", "-a", "--filter", "label="+label, "--format", "{{.Names}}")
	if err != nil {
		return nil, err
	}

	return strings.Fields(res.Output), nil
}

func (e Engine) Logs(ctx context.Context, name string, tail int) (*process.Running, error) {
	return e.docker().Timeout(0).Start(ctx, "docker", "logs", "--follow", "--timestamps", "--tail", strconv.Itoa(tail), name)
}

func (e Engine) Stats(ctx context.Context, name string) (Stats, error) {
	res, err := e.docker().EnsureSuccessful().Run(ctx, "docker", "stats", "--no-stream", "--format", "{{json .}}", name)
	if err != nil {
		return Stats{}, err
	}

	var raw struct{ CPUPerc, MemUsage, MemPerc, NetIO, BlockIO string }
	if err := json.Unmarshal([]byte(res.Output), &raw); err != nil {
		return Stats{}, fmt.Errorf("decoding docker stats: %w", err)
	}

	return Stats{raw.CPUPerc, raw.MemUsage, raw.MemPerc, raw.NetIO, raw.BlockIO}, nil
}

const ProxyContainer = "paas-traefik"

const DNSResolver = "letsencrypt-dns"

// InstallProxy runs Traefik on the proxy network with Let's Encrypt; its dashboard stays off. With a Cloudflare token it
// also gets a DNS-challenge resolver for wildcard certificates; the token reaches Traefik by name from the environment,
// so it never appears on a command line.
func (e Engine) InstallProxy(ctx context.Context, acmeEmail, cloudflareToken string) error {
	if err := e.EnsureNetwork(ctx); err != nil {
		return err
	}

	_ = e.Remove(ctx, ProxyContainer)

	runner := e.docker().EnsureSuccessful()
	args := []string{"run", "-d",
		"--name", ProxyContainer,
		"--restart", "unless-stopped",
		"--network", e.Network,
		"--label", Managed,
		"-p", "80:80", "-p", "443:443",
		"-v", "/var/run/docker.sock:/var/run/docker.sock:ro",
		"-v", "paas-letsencrypt:/letsencrypt",
	}
	if cloudflareToken != "" {
		args = append(args, "-e", "CF_DNS_API_TOKEN")
		runner = runner.Env("CF_DNS_API_TOKEN", cloudflareToken)
	}
	// v3.6+ negotiates the Docker API version; older ones are refused by Docker 29 ("client version 1.24 is too old").
	args = append(args, "traefik:v3.6",
		"--providers.docker=true",
		"--providers.docker.exposedbydefault=false",
		"--providers.docker.network="+e.Network,
		"--entrypoints.web.address=:80",
		"--entrypoints.websecure.address=:443",
		"--certificatesresolvers.letsencrypt.acme.storage=/letsencrypt/acme.json",
		"--certificatesresolvers.letsencrypt.acme.httpchallenge.entrypoint=web",
	)
	// Let's Encrypt doesn't require an email; with one it sends expiry warnings.
	if acmeEmail != "" {
		args = append(args, "--certificatesresolvers.letsencrypt.acme.email="+acmeEmail)
	}
	if cloudflareToken != "" {
		args = append(args,
			"--certificatesresolvers."+DNSResolver+".acme.email="+acmeEmail,
			"--certificatesresolvers."+DNSResolver+".acme.storage=/letsencrypt/acme-dns.json",
			"--certificatesresolvers."+DNSResolver+".acme.dnschallenge.provider=cloudflare",
		)
	}
	_, err := runner.Run(ctx, "docker", args...)

	return err
}

// WriteEnvFile keeps env values off the command line, where process errors and `ps` would show them...
func WriteEnvFile(dir string, env map[string]string) (string, error) {
	file, err := os.CreateTemp(dir, "env-*")
	if err != nil {
		return "", err
	}
	defer file.Close()

	for key, value := range env {
		if strings.ContainsAny(value, "\r\n") {
			return "", fmt.Errorf("env var %s: values can't span lines", key)
		}
		if _, err := fmt.Fprintf(file, "%s=%s\n", key, value); err != nil {
			return "", err
		}
	}

	return file.Name(), nil
}

func (e Engine) simple(ctx context.Context, verb, name string) error {
	_, err := e.docker().EnsureSuccessful().Run(ctx, "docker", verb, name)

	return err
}

// docker starts every docker command, pointed at a remote daemon (through an SSH tunnel's socket) when Host is set.
// UpdatePanel pulls the panel's new image and recreates its containers from a helper container, because the panel
// can't recreate the container it runs in. dir is the host folder of the checkout, mounted at the same path so compose
// resolves the stack's host paths as on the host.
func (e Engine) UpdatePanel(ctx context.Context, image, dir string) error {
	_, err := e.docker().EnsureSuccessful().Run(ctx, "docker", "run", "-d", "--rm", "--name", "deployin-updater",
		"--volume", "/var/run/docker.sock:/var/run/docker.sock", "--volume", dir+":"+dir, "--workdir", dir+"/deploy",
		"--entrypoint", "sh", image, "-c", "docker compose pull && docker compose up -d --wait")

	return err
}

func (e Engine) docker() *process.Runner {
	runner := process.Timeout(2 * time.Minute)
	if e.Host != "" {
		runner = runner.Env("DOCKER_HOST", e.Host)
	}

	return runner
}
