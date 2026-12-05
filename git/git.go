// Package git clones repositories with the git CLI. A token travels in GIT_CONFIG_* variables,
// never in the URL or the arguments, so it can't leak into process errors or build logs.
package git

import (
	"context"
	"encoding/base64"
	"io"
	"strings"
	"time"

	"go.laravel.com/process"
)

type Commit struct {
	SHA     string
	Message string
}

func Clone(ctx context.Context, url, branch, token, dir string, out io.Writer) error {
	runner := process.Timeout(10*time.Minute).
		IdleTimeout(2*time.Minute).
		Env("GIT_TERMINAL_PROMPT", "0").
		Stdout(out).
		Stderr(out).
		EnsureSuccessful()

	if token != "" {
		basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
		runner = runner.
			Env("GIT_CONFIG_COUNT", "1").
			Env("GIT_CONFIG_KEY_0", "http.extraHeader").
			Env("GIT_CONFIG_VALUE_0", "Authorization: Basic "+basic)
	}

	_, err := runner.Run(ctx, "git", "clone", "--depth", "1", "--branch", branch, "--single-branch", "--", url, dir)

	return err
}

func Head(ctx context.Context, dir string) (Commit, error) {
	res, err := process.EnsureSuccessful().Run(ctx, "git", "-C", dir, "log", "-1", "--format=%H%n%s")
	if err != nil {
		return Commit{}, err
	}

	sha, message, _ := strings.Cut(strings.TrimSpace(res.Output), "\n")

	return Commit{SHA: sha, Message: message}, nil
}
