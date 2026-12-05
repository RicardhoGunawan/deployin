package feature_test

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/process"
	"go.laravel.com/processtest"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestCreatingADatabaseGeneratesSecretCredentialsAndDeploys(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	member := client.Create(factories.Membership)
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))
	path := "/environments/" + environment.ID.String() + "/databases"

	client.ActingAs(member.User).Post(path, url.Values{"name": {"main"}, "engine": {"oracle"}}).AssertInvalid("engine")
	client.ActingAs(member.User).Post(path, url.Values{"name": {"main"}, "engine": {"postgres"}}).AssertRedirectContains("/services/")

	service, err := model.Query[models.Service]().WhereEq("name", "main").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if service.DatabaseEngine == nil || *service.DatabaseEngine != "postgres" || service.VolumeName == nil {
		t.Fatalf("expected a postgres database with a volume, got %+v", service)
	}
	client.AssertDatabaseHas("env_vars", db.Values{"service_id": service.ID, "key": "POSTGRES_PASSWORD", "is_secret": true})
	queued.AssertPushed(func(job queuetest.Job[actions.RunDeployment]) bool { return true })

	viewer := client.Create(factories.Membership.State(factories.Role(models.RoleViewer)))
	client.ActingAs(viewer.User).Post(path, url.Values{"name": {"x"}, "engine": {"redis"}}).AssertForbidden()
}

func TestCreatingADatabaseUsesTheChosenVersionAndCredentials(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	member := client.Create(factories.Membership)
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))
	path := "/environments/" + environment.ID.String() + "/databases"
	valid := func(extra url.Values) url.Values {
		values := url.Values{"name": {"orders"}, "engine": {"postgres"}}
		for k, v := range extra {
			values[k] = v
		}
		return values
	}

	client.ActingAs(member.User).Post(path, valid(url.Values{"image": {"postgres:9"}})).AssertInvalid("image")
	client.ActingAs(member.User).Post(path, valid(url.Values{"database_user": {"drop table"}})).AssertInvalid("database_user")
	client.ActingAs(member.User).Post(path, valid(url.Values{"database_password": {"short"}})).AssertInvalid("database_password")
	client.ActingAs(member.User).Post(path, valid(url.Values{"database_password": {"p@ss/word!"}})).AssertInvalid("database_password")
	client.ActingAs(member.User).Post(path, valid(url.Values{
		"image": {"postgres:16-alpine"}, "database_user": {"shop"}, "database_name": {"orders"},
		"database_password": {"Str0ng-pass_word"}, "description": {"Orders DB"},
	})).AssertRedirectContains("/services/")

	service, err := model.Query[models.Service]().With("env_vars").WhereEq("name", "orders").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if service.Image != "postgres:16-alpine" || service.Description == nil || *service.Description != "Orders DB" {
		t.Fatalf("expected the chosen version and description, got %q %v", service.Image, service.Description)
	}
	got := map[string]string{}
	for _, v := range service.EnvVars {
		got[v.Key] = v.Value.Value
	}
	if got["POSTGRES_USER"] != "shop" || got["POSTGRES_DB"] != "orders" || got["POSTGRES_PASSWORD"] != "Str0ng-pass_word" {
		t.Fatalf("expected the chosen credentials, got %v", got)
	}
}

func TestEveryEngineOffersItsDefaultVersionFirst(t *testing.T) {
	for name, engine := range models.DatabaseEngines {
		if len(engine.Images) == 0 || engine.Images[0] != engine.Image || engine.PasswordKey == "" {
			t.Errorf("%s: expected Images to start with %s and a password key", name, engine.Image)
		}
	}
}

func TestDeployingADatabaseStopsTheOldContainerFirstAndMountsItsVolume(t *testing.T) {
	client := tests.New(t)
	processes := processtest.New(client).
		Respond("docker inspect *", processtest.Result{Output: "running \n"}).
		Respond("docker ps *", processtest.Result{Output: "old-db\n"})
	service := client.Create(factories.Service.State(factories.Postgres))
	deployment := queuedDeployment(t, client.Context(), service.ID, service.Image)

	client.Attempt(actions.RunDeployment{DeploymentID: deployment.ID}).AssertSucceeded()

	var removed, started = -1, -1
	for i, cmd := range processes.Ran() {
		line := cmd.String()
		if strings.HasPrefix(line, "docker rm -f old-db") && removed < 0 {
			removed = i
		}
		if strings.HasPrefix(line, "docker run -d") {
			started = i
			private := "--network name=" + service.NetworkName() + ",alias=" + service.Hostname() + ",alias=" + service.Slug()
			if !strings.Contains(line, "--volume "+*service.VolumeName+":/var/lib/postgresql/data") || !strings.Contains(line, private) {
				t.Errorf("expected the volume and the environment network in %q", line)
			}
			if strings.Contains(line, "paas-proxy") {
				t.Errorf("a database without a domain must stay off the shared proxy network: %q", line)
			}
		}
	}
	if removed < 0 || started < 0 || removed > started {
		t.Fatalf("expected the old container removed before the new one starts (removed %d, started %d)", removed, started)
	}
}

func TestBackingUpADatabaseStoresTheDumpAndKeepsTheNewest(t *testing.T) {
	client := tests.New(t)
	processes := processtest.New(client).Respond("docker exec *", processtest.Result{Output: "PGDMP-data"})
	root := t.TempDir()
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.State(factories.Postgres).For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	destination := client.Create(factories.BackupDestination, func(d *models.BackupDestination) {
		d.TeamID = member.TeamID
		d.Config = crypt.NewEncrypted(models.DestinationConfig{Root: root})
	})
	policy := models.BackupPolicy{ServiceID: service.ID, DestinationID: destination.ID, Frequency: "daily", Keep: 1, Enabled: true}
	if err := model.Create(client.Context(), &policy); err != nil {
		t.Fatal(err)
	}

	var paths []string
	for range 2 {
		backup, err := actions.StartBackup(client.Context(), member.TeamID, &service, &destination, "manual")
		if err != nil {
			t.Fatal(err)
		}
		client.Attempt(actions.RunBackup{BackupID: backup.ID}).AssertSucceeded()
		if err := model.Refresh(client.Context(), backup); err != nil {
			t.Fatal(err)
		}
		if backup.Status != models.BackupSuccess || backup.Path == nil {
			t.Fatalf("expected a successful backup, got %+v", backup)
		}
		paths = append(paths, *backup.Path)
		client.Travel(time.Second)
	}

	processes.AssertRanWhere(func(cmd *process.Command) bool {
		return cmd.Program == "docker" && slices.Contains(cmd.Args, *service.ContainerName) && strings.Contains(strings.Join(cmd.Args, " "), "pg_dump")
	})
	data, err := os.ReadFile(filepath.Join(root, paths[1]))
	if err != nil || string(data) != "PGDMP-data" {
		t.Fatalf("expected the dump on disk, got %q (%v)", data, err)
	}
	if _, err := os.Stat(filepath.Join(root, paths[0])); !os.IsNotExist(err) {
		t.Fatalf("expected the older backup pruned, got %v", err)
	}
	client.AssertDatabaseCount("backups", 1)
}

func TestAFailedDumpMarksTheBackupFailed(t *testing.T) {
	client := tests.New(t)
	processtest.New(client).Respond("docker exec *", processtest.Result{ExitCode: 1, ErrorOutput: "connection refused"})
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.State(factories.Postgres))
	destination := client.Create(factories.BackupDestination, func(d *models.BackupDestination) {
		d.TeamID = member.TeamID
		d.Config = crypt.NewEncrypted(models.DestinationConfig{Root: t.TempDir()})
	})

	backup, err := actions.StartBackup(client.Context(), member.TeamID, &service, &destination, "manual")
	if err != nil {
		t.Fatal(err)
	}
	client.Attempt(actions.RunBackup{BackupID: backup.ID}).AssertSucceeded()

	client.AssertDatabaseHas("backups", db.Values{"id": backup.ID, "status": "failed"})
}

func TestRestoringRequiresTheDatabaseNameAndReplacesTheData(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	processes := processtest.New(client)
	root := t.TempDir()
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.State(factories.Postgres).For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	destination := client.Create(factories.BackupDestination, func(d *models.BackupDestination) {
		d.TeamID = member.TeamID
		d.Config = crypt.NewEncrypted(models.DestinationConfig{Root: root})
	})
	if err := os.MkdirAll(filepath.Join(root, "backups"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "backups/one.dump"), []byte("PGDMP"), 0o600); err != nil {
		t.Fatal(err)
	}
	backup := models.Backup{TeamID: member.TeamID, ServiceID: &service.ID, DestinationID: destination.ID, TriggerType: "manual", Status: models.BackupSuccess, Path: new("backups/one.dump")}
	if err := model.Create(client.Context(), &backup); err != nil {
		t.Fatal(err)
	}
	path := "/backups/" + itoa(backup.ID) + "/restore"

	client.ActingAs(member.User).Post(path, url.Values{"confirm": {"wrong"}}).AssertInvalid("confirm")
	queued.AssertNothingPushed()
	client.ActingAs(member.User).Post(path, url.Values{"confirm": {service.Name}}).AssertRedirect("/services/" + service.ID.String())
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "backup.restore_started"})

	client.Attempt(actions.RestoreBackup{BackupID: backup.ID}).AssertSucceeded()

	client.AssertDatabaseHas("backups", db.Values{"id": backup.ID, "restore_status": "success"})
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		return cmd.Program == "docker" && len(cmd.Args) > 2 && cmd.Args[0] == "cp" && cmd.Args[2] == *service.ContainerName+":"+models.RestorePath
	})
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		return strings.Contains(strings.Join(cmd.Args, " "), "pg_restore")
	})
}

func TestDueBackupPoliciesRunOncePerInterval(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.State(factories.Postgres))
	destination := client.Create(factories.BackupDestination, func(d *models.BackupDestination) { d.TeamID = member.TeamID })
	policy := models.BackupPolicy{ServiceID: service.ID, DestinationID: destination.ID, Frequency: "daily", Keep: 3, Enabled: true}
	if err := model.Create(client.Context(), &policy); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := actions.RunDueBackups(client.Context()); err != nil {
			t.Fatal(err)
		}
	}
	client.AssertDatabaseCount("backups", 1)

	client.Travel(25 * time.Hour)
	if err := actions.RunDueBackups(client.Context()); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseCount("backups", 2)
	queued.AssertPushedTimes[actions.RunBackup](2)
}

func TestDestinationsAreValidatedEncryptedAndAdminOnly(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.Membership)
	developer := client.Create(factories.Membership.State(factories.Role(models.RoleDeveloper)), func(m *models.Membership) { m.TeamID = owner.TeamID })

	client.ActingAs(developer.User).Post("/backup-destinations", url.Values{"type": {"local"}, "name": {"Disk"}, "root": {"/var/backups"}}).AssertForbidden()
	client.ActingAs(owner.User).Post("/backup-destinations", url.Values{"type": {"local"}, "name": {"Disk"}, "root": {"/var/../etc"}}).AssertInvalid("root")
	client.ActingAs(owner.User).Post("/backup-destinations", url.Values{"type": {"s3"}, "name": {"S3"}}).AssertInvalid("bucket")
	client.ActingAs(owner.User).Post("/backup-destinations", url.Values{
		"type": {"s3"}, "name": {"S3"}, "bucket": {"acme-backups"}, "region": {"auto"}, "endpoint": {"https://r2.example.com"},
		"access_key_id": {"AKIA"}, "secret_access_key": {"super-secret-key"},
	}).AssertRedirect("/backups")

	stored, err := db.SelectOne[struct {
		Config string `db:"config"`
	}](client.Context(), "select config from backup_destinations where name = 'S3'")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored.Config, "super-secret-key") {
		t.Fatal("destination config is not encrypted")
	}
	client.ActingAs(owner.User).Get("/backups").AssertInertia("Backups/Index").AssertDontSee("super-secret-key")
}

func TestDeletingADatabaseKeepsItsVolumeUnlessAsked(t *testing.T) {
	client := tests.New(t)
	processes := processtest.New(client)
	member := client.Create(factories.Membership)
	keep := client.Create(factories.Service.State(factories.Postgres).For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	drop := client.Create(factories.Service.State(factories.Postgres).For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))

	client.ActingAs(member.User).Delete("/services/" + keep.ID.String()).AssertRedirectContains("/projects/")
	processes.AssertNotRan("docker volume rm " + *keep.VolumeName)

	client.ActingAs(member.User).Delete("/services/" + drop.ID.String() + "?delete_volume=1").AssertRedirectContains("/projects/")
	processes.AssertRan("docker volume rm " + *drop.VolumeName)
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "service.deleted", "subject_id": drop.ID.String()})
}

func TestOnlyTheFirstTeamsOwnerBacksUpThePlatform(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	first := client.Create(factories.Membership)
	other := client.Create(factories.Membership)
	mine := client.Create(factories.BackupDestination, func(d *models.BackupDestination) { d.TeamID = first.TeamID })
	theirs := client.Create(factories.BackupDestination, func(d *models.BackupDestination) { d.TeamID = other.TeamID })

	client.ActingAs(other.User).Post("/platform-backups", url.Values{"destination_id": {itoa(theirs.ID)}}).AssertForbidden()
	client.ActingAs(first.User).Post("/platform-backups", url.Values{"destination_id": {itoa(theirs.ID)}}).AssertInvalid("destination_id")
	client.ActingAs(first.User).Post("/platform-backups", url.Values{"destination_id": {itoa(mine.ID)}}).AssertRedirect("/backups")

	client.AssertDatabaseHas("backups", db.Values{"team_id": first.TeamID, "service_id": nil, "status": "running"})
	client.AssertDatabaseHas("settings", db.Values{"key": actions.PlatformBackupSetting, "value": itoa(mine.ID)})
}
