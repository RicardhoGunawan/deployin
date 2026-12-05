package actions

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/process"
	"go.laravel.com/queue"
	"go.laravel.com/storage"

	"app/cron"
	"app/docker"
	"app/models"
	"app/services"
)

const (
	PlatformBackupSetting = "platform_backup_destination"
	keptPlatformBackups   = 7
	platformDumpImage     = "postgres:17-alpine"
)

var (
	ErrNotBackupable  = errors.New("only deployed databases can be backed up")
	ErrNotRestorable  = errors.New("this backup can't be restored automatically")
	ErrRestoreRunning = errors.New("a restore is already running")
)

// Disk opens a backup destination as a storage disk.
func Disk(ctx context.Context, dest *models.BackupDestination) (*storage.Disk, error) {
	c := dest.Config.Value
	if dest.Type == models.DestinationLocal {
		return storage.Build(ctx, config.LocalDisk{Root: c.Root})
	}

	return storage.Build(ctx, config.S3Disk{
		Bucket:      c.Bucket,
		Region:      c.Region,
		Endpoint:    c.Endpoint,
		PathStyle:   c.PathStyle,
		Credentials: config.AWSCredentials{AccessKeyID: c.AccessKeyID, SecretAccessKey: c.SecretAccessKey},
	})
}

// StartBackup records a backup of a database service, or of the platform's own database when svc is nil, and queues it.
func StartBackup(ctx context.Context, teamID int64, svc *models.Service, dest *models.BackupDestination, trigger string) (*models.Backup, error) {
	backup := models.Backup{TeamID: teamID, DestinationID: dest.ID, TriggerType: trigger, Status: models.BackupRunning}
	if svc != nil {
		if _, ok := svc.Engine(); !ok || svc.ContainerName == nil {
			return nil, ErrNotBackupable
		}
		backup.ServiceID = &svc.ID
	}
	if err := model.Create(ctx, &backup); err != nil {
		return nil, err
	}

	if _, err := queue.Dispatch(ctx, RunBackup{BackupID: backup.ID}); err != nil {
		return nil, err
	}

	return &backup, nil
}

// StartVolumeBackup records an archive of the volume backup's volume and queues it; vb needs its destination loaded.
func StartVolumeBackup(ctx context.Context, vb *models.VolumeBackup, trigger string) (*models.Backup, error) {
	backup := models.Backup{
		TeamID: vb.Destination.TeamID, ServiceID: &vb.ServiceID, VolumeBackupID: &vb.ID,
		DestinationID: vb.DestinationID, TriggerType: trigger, Status: models.BackupRunning,
	}
	if err := model.Create(ctx, &backup); err != nil {
		return nil, err
	}
	if _, err := queue.Dispatch(ctx, RunBackup{BackupID: backup.ID}); err != nil {
		return nil, err
	}

	return &backup, nil
}

type RunBackup struct {
	BackupID int64 `json:"backup_id"`
}

func (RunBackup) JobName() string { return "backups.run" }

func (RunBackup) JobOptions() queue.Options {
	return queue.Options{Timeout: 3 * time.Hour}
}

func (j RunBackup) Handle(ctx context.Context) error {
	backup, err := model.Query[models.Backup]().With("service", "destination", "volume_backup.volume").Find(ctx, j.BackupID)
	if err != nil {
		return err
	}
	if backup.Status != models.BackupRunning {
		return nil
	}

	values := db.Values{"status": models.BackupSuccess, "finished_at": date.Now(ctx)}
	path, size, runErr := runBackup(ctx, &backup)
	if runErr != nil {
		values["status"] = models.BackupFailed
		values["error"] = runErr.Error()
	} else {
		values["path"] = path
		values["size_bytes"] = size
	}
	if err := model.Update(ctx, &backup, values); err != nil {
		return err
	}

	if runErr != nil {
		notify(ctx, backup.TeamID, "Backup failed", backupName(&backup)+": "+runErr.Error())

		return nil
	}

	if err := pruneBackups(ctx, &backup); err != nil {
		slog.WarnContext(ctx, "pruning backups", "backup", backup.ID, "error", err)
	}

	return nil
}

func runBackup(ctx context.Context, backup *models.Backup) (string, int64, error) {
	if err := os.MkdirAll(services.From(ctx).BuildDir, 0o700); err != nil {
		return "", 0, err
	}
	file, err := os.CreateTemp(services.From(ctx).BuildDir, "backup-*")
	if err != nil {
		return "", 0, err
	}
	defer os.Remove(file.Name())
	defer file.Close()

	extension := "dump"
	if vb := backup.VolumeBackup; vb != nil {
		extension = "tar.gz"
		err = archiveVolume(ctx, backup.Service, vb, file)
	} else if svc := backup.Service; svc != nil {
		engine, ok := svc.Engine()
		if !ok || svc.ContainerName == nil {
			return "", 0, ErrNotBackupable
		}
		extension = engine.Extension
		var host docker.Engine
		if host, err = EngineFor(ctx, svc); err == nil {
			err = host.Dump(ctx, *svc.ContainerName, engine.Dump, file)
		}
	} else {
		err = dumpPlatform(ctx, file)
	}
	if err != nil {
		return "", 0, fmt.Errorf("dumping: %w", err)
	}

	size, err := file.Seek(0, io.SeekCurrent)
	if err != nil {
		return "", 0, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", 0, err
	}

	disk, err := Disk(ctx, backup.Destination)
	if err != nil {
		return "", 0, fmt.Errorf("opening the destination: %w", err)
	}

	path := "backups/" + backupFolder(backup) + "/" + date.Now(ctx).UTC().Format("20060102-150405") + "-" + fmt.Sprint(backup.ID) + "." + extension
	if err := disk.WriteStream(ctx, path, file); err != nil {
		return "", 0, fmt.Errorf("uploading: %w", err)
	}

	return path, size, nil
}

// archiveVolume tars the volume, stopping the container meanwhile when asked so files aren't caught mid-write.
func archiveVolume(ctx context.Context, svc *models.Service, vb *models.VolumeBackup, w io.Writer) error {
	if svc == nil || vb.Volume == nil {
		return ErrNotBackupable
	}
	host, err := EngineFor(ctx, svc)
	if err != nil {
		return err
	}
	if vb.TurnOff && svc.ContainerName != nil {
		if err := host.Stop(ctx, *svc.ContainerName); err != nil {
			return fmt.Errorf("stopping the container: %w", err)
		}
		defer func() {
			if err := host.Start(context.WithoutCancel(ctx), *svc.ContainerName); err != nil {
				slog.ErrorContext(ctx, "restarting after a volume backup", "service", svc.ID, "error", err)
			}
		}()
	}

	return host.ArchiveVolume(ctx, vb.Volume.DockerName(svc), w)
}

// dumpPlatform exports the panel's own Postgres database, with pg_dump from the host or, without one, from the postgres image.
func dumpPlatform(ctx context.Context, w io.Writer) error {
	u, err := url.Parse(config.From(ctx).Database.URL)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return errors.New("the platform database isn't a Postgres URL")
	}
	password, _ := u.User.Password()
	host, port := u.Hostname(), u.Port()
	if port == "" {
		port = "5432"
	}
	args := []string{"--format=custom", "--host", host, "--port", port, "--username", u.User.Username(), "--dbname", strings.TrimPrefix(u.Path, "/")}

	program := "pg_dump"
	if _, err := exec.LookPath("pg_dump"); err != nil {
		if host == "127.0.0.1" || host == "localhost" {
			args[2] = "host.docker.internal"
		}
		args = append([]string{"run", "--rm", "--add-host", "host.docker.internal:host-gateway", "--env", "PGPASSWORD", platformDumpImage, "pg_dump"}, args...)
		program = "docker"
	}

	var stderr strings.Builder
	_, err = process.Env("PGPASSWORD", password).Stdout(w).Stderr(&stderr).Quietly().EnsureSuccessful().Timeout(2*time.Hour).Run(ctx, program, args...)
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}

	return nil
}

// pruneBackups deletes the oldest successful backups past the policy's (or the platform's) limit, files first.
func pruneBackups(ctx context.Context, backup *models.Backup) error {
	keep := int64(keptPlatformBackups)
	query := models.TeamBackups(backup.TeamID).WhereEq("status", models.BackupSuccess)
	if vb := backup.VolumeBackup; vb != nil {
		keep = vb.Keep
		query = query.WhereEq("volume_backup_id", vb.ID)
	} else if backup.ServiceID != nil {
		policy, err := model.Query[models.BackupPolicy]().WhereEq("service_id", *backup.ServiceID).First(ctx)
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return nil
		}
		if err != nil {
			return err
		}
		keep = policy.Keep
		query = query.WhereEq("service_id", *backup.ServiceID).WhereNull("volume_backup_id")
	} else {
		query = query.WhereNull("service_id")
	}

	old, err := query.With("destination").Latest("created_at").Offset(int(keep)).Get(ctx)
	if err != nil {
		return err
	}
	for _, b := range old {
		disk, err := Disk(ctx, b.Destination)
		if err != nil {
			return err
		}
		if b.Path != nil {
			if err := disk.Delete(ctx, *b.Path); err != nil {
				return err
			}
		}
		if err := model.Delete(ctx, &b); err != nil {
			return err
		}
	}

	return nil
}

// StartRestore queues a restore that overwrites the database's current data; callers must have the user's explicit confirmation.
func StartRestore(ctx context.Context, backup *models.Backup) error {
	svc := backup.Service
	if svc == nil || backup.Status != models.BackupSuccess || backup.Path == nil {
		return ErrNotRestorable
	}
	if engine, ok := svc.Engine(); !ok || len(engine.Restore) == 0 || svc.ContainerName == nil {
		return ErrNotRestorable
	}
	if backup.RestoreStatus != nil && *backup.RestoreStatus == string(models.BackupRunning) {
		return ErrRestoreRunning
	}

	if err := model.Update(ctx, backup, db.Values{"restore_status": models.BackupRunning, "restore_error": nil}); err != nil {
		return err
	}
	_, err := queue.Dispatch(ctx, RestoreBackup{BackupID: backup.ID})

	return err
}

type RestoreBackup struct {
	BackupID int64 `json:"backup_id"`
}

func (RestoreBackup) JobName() string { return "backups.restore" }

func (RestoreBackup) JobOptions() queue.Options {
	return queue.Options{Timeout: 3 * time.Hour}
}

func (j RestoreBackup) Handle(ctx context.Context) error {
	backup, err := model.Query[models.Backup]().With("service", "destination").Find(ctx, j.BackupID)
	if err != nil {
		return err
	}

	values := db.Values{"restore_status": models.BackupSuccess, "restored_at": date.Now(ctx)}
	if err := restore(ctx, &backup); err != nil {
		values["restore_status"] = models.BackupFailed
		values["restore_error"] = err.Error()
		notify(ctx, backup.TeamID, "Restore failed", backupName(&backup)+": "+err.Error())
	}

	return model.Update(ctx, &backup, values)
}

func restore(ctx context.Context, backup *models.Backup) error {
	svc := backup.Service
	engine, ok := svc.Engine()
	if !ok || len(engine.Restore) == 0 || svc.ContainerName == nil || backup.Path == nil {
		return ErrNotRestorable
	}

	disk, err := Disk(ctx, backup.Destination)
	if err != nil {
		return err
	}
	src, err := disk.ReadStream(ctx, *backup.Path)
	if err != nil {
		return fmt.Errorf("downloading: %w", err)
	}
	defer src.Close()

	if err := os.MkdirAll(services.From(ctx).BuildDir, 0o700); err != nil {
		return err
	}
	local := filepath.Join(services.From(ctx).BuildDir, fmt.Sprintf("restore-%d", backup.ID))
	file, err := os.OpenFile(local, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer os.Remove(local)
	_, err = io.Copy(file, src)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("downloading: %w", err)
	}

	dockerEngine, err := EngineFor(ctx, svc)
	if err != nil {
		return err
	}
	container := *svc.ContainerName
	if err := dockerEngine.CopyTo(ctx, local, container, models.RestorePath); err != nil {
		return fmt.Errorf("copying into the container: %w", err)
	}
	defer dockerEngine.Dump(context.WithoutCancel(ctx), container, []string{"rm", "-f", models.RestorePath}, io.Discard)

	return dockerEngine.Dump(ctx, container, engine.Restore, io.Discard)
}

// RunDueBackups starts each enabled policy's backup once its interval has passed.
func RunDueBackups(ctx context.Context) error {
	now := date.Now(ctx)

	policies, err := model.Query[models.BackupPolicy]().With("service").WhereEq("enabled", true).Get(ctx)
	if err != nil {
		return err
	}

	var errs []error
	for _, policy := range policies {
		interval := models.BackupFrequencies[policy.Frequency]
		if interval == 0 || (policy.LastRunAt != nil && now.Sub(*policy.LastRunAt) < interval) {
			continue
		}
		if err := model.Update(ctx, &policy, db.Values{"last_run_at": now}); err != nil {
			return err
		}

		dest, err := model.Find[models.BackupDestination](ctx, policy.DestinationID)
		if err != nil {
			return err
		}
		if _, err := StartBackup(ctx, dest.TeamID, policy.Service, &dest, "schedule"); err != nil {
			errs = append(errs, fmt.Errorf("service %s: %w", policy.ServiceID, err))
		}
	}

	return errors.Join(errs...)
}

// RunDueVolumeBackups starts each enabled volume backup whose cron matches the current minute, once per minute.
func RunDueVolumeBackups(ctx context.Context) error {
	now := date.Now(ctx).Truncate(time.Minute)

	due, err := model.Query[models.VolumeBackup]().With("destination").WhereEq("enabled", true).Get(ctx)
	if err != nil {
		return err
	}

	var errs []error
	for _, vb := range due {
		schedule, err := cron.Parse(vb.Cron)
		if err != nil || !schedule.Matches(now) || (vb.LastRunAt != nil && !vb.LastRunAt.Before(now)) {
			continue
		}
		if err := model.Update(ctx, &vb, db.Values{"last_run_at": now}); err != nil {
			return err
		}
		if _, err := StartVolumeBackup(ctx, &vb, "schedule"); err != nil {
			errs = append(errs, fmt.Errorf("volume backup %d: %w", vb.ID, err))
		}
	}

	return errors.Join(errs...)
}

// BackupPlatform backs up the panel's own database to the destination the owner chose, if any.
func BackupPlatform(ctx context.Context) error {
	id, err := models.Setting(ctx, PlatformBackupSetting)
	if err != nil || id == "" {
		return err
	}

	dest, err := model.Find[models.BackupDestination](ctx, id)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil
	}
	if err != nil {
		return err
	}

	_, err = StartBackup(ctx, dest.TeamID, nil, &dest, "schedule")

	return err
}

func backupFolder(backup *models.Backup) string {
	if backup.Service == nil {
		return "platform"
	}
	if vb := backup.VolumeBackup; vb != nil && vb.Volume != nil {
		return backup.Service.Slug() + "/volumes/" + vb.Volume.Name
	}

	return backup.Service.Slug()
}

func backupName(backup *models.Backup) string {
	if backup.Service == nil {
		return "Platform database"
	}

	return backup.Service.Name
}
