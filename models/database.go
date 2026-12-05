package models

import (
	"time"
	"uuid"

	"go.laravel.com/crypt"
	"go.laravel.com/model"
)

// DatabaseEngine describes a one-click database. Every command is fixed text that reads credentials from the container's own environment,
// so secrets never appear on the host's command line.
type DatabaseEngine struct {
	Name      string
	Image     string
	Port      int64
	DataDir   string
	Command   []string
	Extension string
	Dump      []string
	Restore   []string // reads the dump from RestorePath; empty when restoring isn't supported
	Env       func(user, password, database string) map[string]string
	URL       func(env map[string]string, host string) string
	// Images are the versions offered when creating one; Image, the default, is first.
	Images []string
	// Keys name the variables holding the user, password and database name ("" when the engine has none).
	UserKey, PasswordKey, DatabaseKey string
}

const RestorePath = "/tmp/paas-restore"

func script(s string) []string { return []string{"sh", "-c", s} }

var DatabaseEngines = map[string]DatabaseEngine{
	"postgres": {
		Name: "PostgreSQL", Image: "postgres:17-alpine", Port: 5432, DataDir: "/var/lib/postgresql/data", Extension: "dump",
		Images: []string{"postgres:17-alpine", "postgres:16-alpine", "postgres:15-alpine", "postgres:14-alpine"}, UserKey: "POSTGRES_USER", PasswordKey: "POSTGRES_PASSWORD", DatabaseKey: "POSTGRES_DB",
		Dump:    script(`pg_dump -U "$POSTGRES_USER" -Fc "$POSTGRES_DB"`),
		Restore: script(`pg_restore -U "$POSTGRES_USER" -d "$POSTGRES_DB" --clean --if-exists --no-owner ` + RestorePath),
		Env: func(user, password, database string) map[string]string {
			return map[string]string{"POSTGRES_USER": user, "POSTGRES_PASSWORD": password, "POSTGRES_DB": database}
		},
		URL: func(env map[string]string, host string) string {
			return "postgres://" + env["POSTGRES_USER"] + ":" + env["POSTGRES_PASSWORD"] + "@" + host + ":5432/" + env["POSTGRES_DB"]
		},
	},
	"mysql": {
		Name: "MySQL", Image: "mysql:8.4", Port: 3306, DataDir: "/var/lib/mysql", Extension: "sql",
		Images: []string{"mysql:8.4", "mysql:8.0"}, UserKey: "MYSQL_USER", PasswordKey: "MYSQL_PASSWORD", DatabaseKey: "MYSQL_DATABASE",
		Dump:    script(`MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysqldump -uroot --single-transaction --routines --databases "$MYSQL_DATABASE"`),
		Restore: script(`MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot < ` + RestorePath),
		Env: func(user, password, database string) map[string]string {
			return map[string]string{"MYSQL_ROOT_PASSWORD": password, "MYSQL_USER": user, "MYSQL_PASSWORD": password, "MYSQL_DATABASE": database}
		},
		URL: func(env map[string]string, host string) string {
			return "mysql://" + env["MYSQL_USER"] + ":" + env["MYSQL_PASSWORD"] + "@" + host + ":3306/" + env["MYSQL_DATABASE"]
		},
	},
	"mariadb": {
		Name: "MariaDB", Image: "mariadb:11.4", Port: 3306, DataDir: "/var/lib/mysql", Extension: "sql",
		Images: []string{"mariadb:11.4", "mariadb:10.11", "mariadb:10.6"}, UserKey: "MARIADB_USER", PasswordKey: "MARIADB_PASSWORD", DatabaseKey: "MARIADB_DATABASE",
		Dump:    script(`MYSQL_PWD="$MARIADB_ROOT_PASSWORD" mariadb-dump -uroot --single-transaction --routines --databases "$MARIADB_DATABASE"`),
		Restore: script(`MYSQL_PWD="$MARIADB_ROOT_PASSWORD" mariadb -uroot < ` + RestorePath),
		Env: func(user, password, database string) map[string]string {
			return map[string]string{"MARIADB_ROOT_PASSWORD": password, "MARIADB_USER": user, "MARIADB_PASSWORD": password, "MARIADB_DATABASE": database}
		},
		URL: func(env map[string]string, host string) string {
			return "mysql://" + env["MARIADB_USER"] + ":" + env["MARIADB_PASSWORD"] + "@" + host + ":3306/" + env["MARIADB_DATABASE"]
		},
	},
	"mongodb": {
		Name: "MongoDB", Image: "mongo:8", Port: 27017, DataDir: "/data/db", Extension: "archive.gz",
		Images: []string{"mongo:8", "mongo:7", "mongo:6"}, UserKey: "MONGO_INITDB_ROOT_USERNAME", PasswordKey: "MONGO_INITDB_ROOT_PASSWORD", DatabaseKey: "",
		Dump:    script(`mongodump --quiet --archive --gzip -u "$MONGO_INITDB_ROOT_USERNAME" -p "$MONGO_INITDB_ROOT_PASSWORD" --authenticationDatabase admin`),
		Restore: script(`mongorestore --quiet --drop --gzip --archive=` + RestorePath + ` -u "$MONGO_INITDB_ROOT_USERNAME" -p "$MONGO_INITDB_ROOT_PASSWORD" --authenticationDatabase admin`),
		Env: func(user, password, _ string) map[string]string {
			return map[string]string{"MONGO_INITDB_ROOT_USERNAME": user, "MONGO_INITDB_ROOT_PASSWORD": password}
		},
		URL: func(env map[string]string, host string) string {
			return "mongodb://" + env["MONGO_INITDB_ROOT_USERNAME"] + ":" + env["MONGO_INITDB_ROOT_PASSWORD"] + "@" + host + ":27017/?authSource=admin"
		},
	},
	"redis": {
		Name: "Redis", Image: "redis:7-alpine", Port: 6379, DataDir: "/data", Extension: "rdb",
		Images: []string{"redis:7-alpine", "redis:8-alpine", "redis:6-alpine"}, UserKey: "", PasswordKey: "REDIS_PASSWORD", DatabaseKey: "",
		Command: script(`exec redis-server --appendonly yes --requirepass "$REDIS_PASSWORD"`),
		Dump:    script(`redis-cli -a "$REDIS_PASSWORD" --no-auth-warning --rdb /tmp/paas-dump.rdb >/dev/null && cat /tmp/paas-dump.rdb && rm /tmp/paas-dump.rdb`),
		Env: func(_, password, _ string) map[string]string {
			return map[string]string{"REDIS_PASSWORD": password}
		},
		URL: func(env map[string]string, host string) string {
			return "redis://:" + env["REDIS_PASSWORD"] + "@" + host + ":6379"
		},
	},
}

func DatabaseEngineNames() []string {
	return []string{"postgres", "mysql", "mariadb", "mongodb", "redis"}
}

// Engine returns the service's database engine, if it is a database.
func (s *Service) Engine() (DatabaseEngine, bool) {
	if s.DatabaseEngine == nil {
		return DatabaseEngine{}, false
	}
	engine, ok := DatabaseEngines[*s.DatabaseEngine]

	return engine, ok
}

type DestinationType string

const (
	DestinationLocal DestinationType = "local"
	DestinationS3    DestinationType = "s3"
)

type DestinationConfig struct {
	Root            string `json:"root,omitzero"`
	Bucket          string `json:"bucket,omitzero"`
	Region          string `json:"region,omitzero"`
	Endpoint        string `json:"endpoint,omitzero"`
	PathStyle       bool   `json:"path_style,omitzero"`
	AccessKeyID     string `json:"access_key_id,omitzero"`
	SecretAccessKey string `json:"secret_access_key,omitzero"`
}

type BackupDestination struct {
	ID        int64                              `json:"id"`
	TeamID    int64                              `json:"team_id"`
	Type      DestinationType                    `json:"type"`
	Name      string                             `json:"name"`
	Config    crypt.Encrypted[DestinationConfig] `json:"-"`
	CreatedAt time.Time                          `json:"created_at"`
	UpdatedAt time.Time                          `json:"updated_at"`

	Team *Team `json:"-" model:"belongs_to"`
}

var BackupFrequencies = map[string]time.Duration{
	"hourly": time.Hour,
	"daily":  24 * time.Hour,
	"weekly": 7 * 24 * time.Hour,
}

type BackupPolicy struct {
	ID            int64      `json:"id"`
	ServiceID     uuid.UUID  `json:"service_id"`
	DestinationID int64      `json:"destination_id"`
	Frequency     string     `json:"frequency"`
	Keep          int64      `json:"keep" db:",default"`
	Enabled       bool       `json:"enabled" db:",default"`
	LastRunAt     *time.Time `json:"last_run_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`

	Service *Service `json:"service,omitzero" model:"belongs_to"`
}

type BackupStatus string

const (
	BackupRunning BackupStatus = "running"
	BackupSuccess BackupStatus = "success"
	BackupFailed  BackupStatus = "failed"
)

type Backup struct {
	ID             int64        `json:"id"`
	TeamID         int64        `json:"team_id"`
	ServiceID      *uuid.UUID   `json:"service_id"`
	VolumeBackupID *int64       `json:"volume_backup_id"`
	DestinationID  int64        `json:"destination_id"`
	TriggerType    string       `json:"trigger_type"`
	Status         BackupStatus `json:"status"`
	Path           *string      `json:"path"`
	SizeBytes      *int64       `json:"size_bytes"`
	Error          *string      `json:"error"`
	StartedAt      *time.Time   `json:"started_at"`
	FinishedAt     *time.Time   `json:"finished_at"`
	RestoreStatus  *string      `json:"restore_status"`
	RestoreError   *string      `json:"restore_error"`
	RestoredAt     *time.Time   `json:"restored_at"`
	CreatedAt      time.Time    `json:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at"`

	Service      *Service           `json:"service,omitzero" model:"belongs_to"`
	Destination  *BackupDestination `json:"destination,omitzero" model:"belongs_to"`
	VolumeBackup *VolumeBackup      `json:"-" model:"belongs_to"`
}

func TeamDestinations(teamID int64) *model.Builder[BackupDestination] {
	return model.Query[BackupDestination]().WhereEq("team_id", teamID)
}

func TeamBackups(teamID int64) *model.Builder[Backup] {
	return model.Query[Backup]().WhereEq("team_id", teamID)
}
