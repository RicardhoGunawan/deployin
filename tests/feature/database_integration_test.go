//go:build integration

package feature_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/process"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/services"
	"app/tests"
)

func TestDockerBacksUpAndRestoresARealPostgres(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	engine := services.From(ctx).Docker
	engine.Network = "paas-test"
	services.From(ctx).Docker = engine

	member := client.Create(factories.Membership)
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))
	svc, err := actions.CreateDatabase(ctx, &environment, nil, "itdb", "postgres", nil, actions.DatabaseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := actions.DeleteService(ctx, svc, true); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		_, _ = process.Run(ctx, "docker", "network", "rm", engine.Network)
	}()

	deployment, err := model.Query[models.Deployment]().WhereEq("service_id", svc.ID).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	client.Attempt(actions.RunDeployment{DeploymentID: deployment.ID}).AssertSucceeded()
	client.AssertDatabaseHas("deployments", db.Values{"id": deployment.ID, "status": "success"})
	if err := model.Refresh(ctx, svc); err != nil {
		t.Fatal(err)
	}

	psql := func(sql string) string {
		t.Helper()
		var out string
		for range 30 {
			res, err := process.Run(ctx, "docker", "exec", *svc.ContainerName, "psql", "-U", "app", "-d", "app", "-tAc", sql)
			if err == nil && res.Successful() {
				return strings.TrimSpace(res.Output)
			}
			out = res.ErrorOutput
			time.Sleep(time.Second)
		}
		t.Fatalf("psql %q: %s", sql, out)
		return ""
	}
	psql("create table notes (body text); insert into notes values ('keep me')")

	root := t.TempDir()
	destination := client.Create(factories.BackupDestination, func(d *models.BackupDestination) {
		d.TeamID = member.TeamID
		d.Config = crypt.NewEncrypted(models.DestinationConfig{Root: root})
	})
	backup, err := actions.StartBackup(ctx, member.TeamID, svc, &destination, "manual")
	if err != nil {
		t.Fatal(err)
	}
	client.Attempt(actions.RunBackup{BackupID: backup.ID}).AssertSucceeded()
	if err := model.Refresh(ctx, backup); err != nil {
		t.Fatal(err)
	}
	if backup.Status != models.BackupSuccess || backup.SizeBytes == nil || *backup.SizeBytes == 0 {
		t.Fatalf("expected a successful backup, got %+v (error %v)", backup, backup.Error)
	}

	psql("delete from notes")
	if got := psql("select count(*) from notes"); got != "0" {
		t.Fatalf("expected the rows gone, got %s", got)
	}

	backup.Service = svc
	if err := actions.StartRestore(ctx, backup); err != nil {
		t.Fatal(err)
	}
	client.Attempt(actions.RestoreBackup{BackupID: backup.ID}).AssertSucceeded()
	client.AssertDatabaseHas("backups", db.Values{"id": backup.ID, "restore_status": "success"})
	if got := psql("select body from notes"); got != "keep me" {
		t.Fatalf("expected the row restored, got %q", got)
	}

	platform, err := actions.StartBackup(ctx, member.TeamID, nil, &destination, "manual")
	if err != nil {
		t.Fatal(err)
	}
	client.Attempt(actions.RunBackup{BackupID: platform.ID}).AssertSucceeded()
	if err := model.Refresh(ctx, platform); err != nil {
		t.Fatal(err)
	}
	if platform.Status != models.BackupSuccess {
		t.Fatalf("platform backup failed: %v", *platform.Error)
	}
	data, err := os.ReadFile(root + "/" + *platform.Path)
	if err != nil || !strings.HasPrefix(string(data), "PGDMP") {
		t.Fatalf("expected a custom-format dump, got %d bytes (%v)", len(data), err)
	}
}
