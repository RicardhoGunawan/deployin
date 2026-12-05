package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addGitBuilds(ctx context.Context) error {
	err := schema.Alter(ctx, "services", func(table *schema.Blueprint) {
		table.String("git_repo_url").Nullable()
		table.String("git_branch").Nullable()
		table.Text("git_token").Nullable()
		table.String("build_path").Default(".")
		table.String("dockerfile_path").Default("Dockerfile")
		table.String("healthcheck_path").Nullable()
		table.String("pre_deploy_command").Nullable()
		table.String("post_deploy_command").Nullable()
		table.Boolean("auto_deploy").Default(false)
		table.Text("webhook_secret").Nullable()
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "deployments", func(table *schema.Blueprint) {
		table.String("commit_sha").Nullable()
		table.Text("commit_message").Nullable()
		table.UUID("rollback_of").Nullable()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "env_vars", func(table *schema.Blueprint) {
		table.Boolean("is_build_time").Default(false)
	})
}
