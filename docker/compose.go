package docker

import (
	"context"
	"io"
	"os"
	"strconv"
	"time"

	"go.laravel.com/process"
)

// compose runs docker compose without the panel's own environment: compose interpolates ${VAR} from its environment,
// so only the service's variables may be there, never the panel's secrets.
func (e Engine) compose(env map[string]string) *process.Runner {
	runner := process.WithoutInheritingEnv().Timeout(2*time.Minute).Env("PATH", os.Getenv("PATH")).Env("HOME", os.Getenv("HOME"))
	if e.Host != "" {
		runner = runner.Env("DOCKER_HOST", e.Host)
	}
	for key, value := range env {
		runner = runner.Env(key, value)
	}

	return runner
}

// ComposeConfig reads a compose file as JSON without interpolating variables or loading other files' contents.
func (e Engine) ComposeConfig(ctx context.Context, dir, file string) ([]byte, error) {
	res, err := e.compose(nil).Dir(dir).EnsureSuccessful().Run(ctx, "docker", "compose", "-p", "paas-validate", "-f", file,
		"config", "--format", "json", "--no-interpolate", "--no-normalize", "--no-path-resolution")
	if err != nil {
		return nil, err
	}

	return []byte(res.Output), nil
}

func (e Engine) ComposeUp(ctx context.Context, project, dir string, files []string, env map[string]string, out io.Writer) error {
	args := []string{"compose", "-p", project}
	for _, file := range files {
		args = append(args, "-f", file)
	}
	args = append(args, "up", "-d", "--remove-orphans", "--wait", "--wait-timeout", "180")

	_, err := e.compose(env).Dir(dir).Stdout(out).Stderr(out).Quietly().Timeout(30*time.Minute).IdleTimeout(10*time.Minute).
		EnsureSuccessful().Run(ctx, "docker", args...)

	return err
}

// ComposeDown removes the project's containers and networks, and its volumes only when the user confirmed it.
func (e Engine) ComposeDown(ctx context.Context, project string, volumes bool) error {
	args := []string{"compose", "-p", project, "down", "--remove-orphans"}
	if volumes {
		args = append(args, "--volumes")
	}
	_, err := e.compose(nil).EnsureSuccessful().Timeout(10*time.Minute).Run(ctx, "docker", args...)

	return err
}

// Compose runs start, stop or restart on every container of the project.
func (e Engine) Compose(ctx context.Context, project, action string) error {
	_, err := e.compose(nil).EnsureSuccessful().Timeout(10*time.Minute).Run(ctx, "docker", "compose", "-p", project, action)

	return err
}

func (e Engine) ComposeLogs(ctx context.Context, project string, tail int) (*process.Running, error) {
	return e.compose(nil).Timeout(0).Start(ctx, "docker", "compose", "-p", project, "logs", "--follow", "--no-color", "--timestamps", "--tail", strconv.Itoa(tail))
}

func (e Engine) ComposeExec(ctx context.Context, project, service string, command []string, out io.Writer) error {
	args := append([]string{"compose", "-p", project, "exec", "-T", service}, command...)
	_, err := e.compose(nil).Stdout(out).Stderr(out).Quietly().Timeout(time.Hour).EnsureSuccessful().Run(ctx, "docker", args...)

	return err
}
