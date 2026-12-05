package feature_test

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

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

func TestPatchesAreValidatedAndOnlyForBuiltServices(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	environment := factories.Environment.For("project", factories.Project.For("team", member.Team))
	service := client.Create(factories.Service.State(factories.FromGit).For("environment", environment))
	image := client.Create(factories.Service.For("environment", environment))
	path := "/services/" + service.ID.String() + "/patches"
	as := client.ActingAs(member.User)

	for _, bad := range []string{"/etc/passwd", "../outside", "a/../../b", ".git/config", "dir/"} {
		as.Post(path, url.Values{"type": {"create"}, "file_path": {bad}, "content": {"x"}}).AssertInvalid("file_path")
	}
	as.Post("/services/"+image.ID.String()+"/patches", url.Values{"type": {"create"}, "file_path": {"a.txt"}}).AssertInvalid("file_path")
	as.Post(path, url.Values{"type": {"update"}, "file_path": {"config/app.yml"}, "content": {"debug: false"}, "enabled": {"1"}}).
		AssertRedirect("/services/" + service.ID.String())
	as.Post(path, url.Values{"type": {"create"}, "file_path": {"config/app.yml"}}).AssertInvalid("file_path")

	patch, err := model.Query[models.ServicePatch]().WhereEq("service_id", service.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Put("/patches/"+strconv.FormatInt(patch.ID, 10), url.Values{"type": {"update"}, "file_path": {"config/app.yml"}, "content": {"debug: true"}}).AssertRedirect("/services/" + service.ID.String())
	client.AssertDatabaseHas("service_patches", db.Values{"id": patch.ID, "content": "debug: true", "enabled": false})

	viewer := client.Create(factories.Membership.State(factories.Role(models.RoleViewer)), func(m *models.Membership) { m.TeamID = member.TeamID })
	client.ActingAs(viewer.User).Delete("/patches/" + strconv.FormatInt(patch.ID, 10)).AssertForbidden()
	outsider := client.Create(factories.Membership)
	client.ActingAs(outsider.User).Delete("/patches/" + strconv.FormatInt(patch.ID, 10)).AssertNotFound()
	as.Delete("/patches/" + strconv.FormatInt(patch.ID, 10)).AssertRedirect("/services/" + service.ID.String())
	client.AssertDatabaseCount("service_patches", 0)
}

func TestVolumeBackupsArchiveTheServicesOwnVolumeToATeamDestination(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.State(factories.Deployed).For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	other := client.Create(factories.Service)
	volume := models.ServiceVolume{ServiceID: service.ID, Name: "uploads", MountPath: "/app/uploads"}
	foreign := models.ServiceVolume{ServiceID: other.ID, Name: "data", MountPath: "/data"}
	for _, v := range []*models.ServiceVolume{&volume, &foreign} {
		if err := model.Create(client.Context(), v); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	destination := client.Create(factories.BackupDestination, func(d *models.BackupDestination) {
		d.TeamID = member.TeamID
		d.Config = crypt.NewEncrypted(models.DestinationConfig{Root: root})
	})
	theirs := client.Create(factories.BackupDestination)
	path := "/services/" + service.ID.String() + "/volume-backups"
	form := func(volumeID, destinationID int64, cronExpr string) url.Values {
		return url.Values{"name": {"nightly"}, "volume_id": {strconv.FormatInt(volumeID, 10)}, "destination_id": {strconv.FormatInt(destinationID, 10)},
			"cron": {cronExpr}, "keep": {"1"}, "turn_off": {"1"}, "enabled": {"1"}}
	}
	as := client.ActingAs(member.User)

	as.Post(path, form(foreign.ID, destination.ID, "0 3 * * *")).AssertInvalid("volume_id")
	as.Post(path, form(volume.ID, theirs.ID, "0 3 * * *")).AssertInvalid("destination_id")
	as.Post(path, form(volume.ID, destination.ID, "not cron")).AssertInvalid("cron")
	as.Post(path, form(volume.ID, destination.ID, "0 3 * * *")).AssertRedirect("/services/" + service.ID.String())

	vb, err := model.Query[models.VolumeBackup]().WhereEq("service_id", service.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	viewer := client.Create(factories.Membership.State(factories.Role(models.RoleViewer)), func(m *models.Membership) { m.TeamID = member.TeamID })
	client.ActingAs(viewer.User).Post("/volume-backups/"+strconv.FormatInt(vb.ID, 10)+"/runs", nil).AssertForbidden()
	as.Post("/volume-backups/"+strconv.FormatInt(vb.ID, 10)+"/runs", nil).AssertRedirect("/services/" + service.ID.String())
	queued.AssertPushedTimes[actions.RunBackup](1)

	processes := processtest.New(client).Respond("docker run *", processtest.Result{Output: "TARGZ"})
	backup, err := model.Query[models.Backup]().WhereEq("volume_backup_id", vb.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.Attempt(actions.RunBackup{BackupID: backup.ID}).AssertSucceeded()
	if err := model.Refresh(client.Context(), &backup); err != nil {
		t.Fatal(err)
	}
	if backup.Status != models.BackupSuccess || backup.Path == nil || !strings.HasSuffix(*backup.Path, ".tar.gz") {
		t.Fatalf("expected an uploaded archive, got %+v (error %v)", backup, backup.Error)
	}
	if data, _ := os.ReadFile(filepath.Join(root, *backup.Path)); string(data) != "TARGZ" {
		t.Fatalf("expected the archive on disk, got %q", data)
	}
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		return slices.Contains(cmd.Args, volume.DockerName(&service)+":/volume:ro")
	})
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		return slices.Equal(cmd.Args, []string{"stop", *service.ContainerName})
	})
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		return slices.Equal(cmd.Args, []string{"start", *service.ContainerName})
	})
}
