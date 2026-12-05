package models

import (
	"time"
	"uuid"

	"go.laravel.com/model"
)

const (
	PatchCreate = "create"
	PatchUpdate = "update"
	PatchDelete = "delete"
)

// ServicePatch changes one file of the cloned code before every build, so a fix needn't be committed upstream.
type ServicePatch struct {
	ID        int64     `json:"id"`
	ServiceID uuid.UUID `json:"service_id"`
	Type      string    `json:"type"`
	FilePath  string    `json:"file_path"`
	Content   string    `json:"content"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Service   *Service  `json:"-" model:"belongs_to"`
}

// VolumeBackup archives one of the service's named volumes to a destination on a cron schedule.
type VolumeBackup struct {
	ID            int64      `json:"id"`
	ServiceID     uuid.UUID  `json:"service_id"`
	VolumeID      int64      `json:"volume_id"`
	DestinationID int64      `json:"destination_id"`
	Name          string     `json:"name"`
	Cron          string     `json:"cron"`
	Keep          int64      `json:"keep"`
	TurnOff       bool       `json:"turn_off"`
	Enabled       bool       `json:"enabled"`
	LastRunAt     *time.Time `json:"last_run_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`

	Service     *Service           `json:"-" model:"belongs_to"`
	Volume      *ServiceVolume     `json:"volume,omitzero" model:"belongs_to,foreign_key=volume_id"`
	Destination *BackupDestination `json:"-" model:"belongs_to"`
}

func TeamServicePatches(teamID int64) *model.Builder[ServicePatch] {
	return model.Query[ServicePatch]().WhereRelationEq("service.environment.project", "team_id", teamID)
}

func TeamVolumeBackups(teamID int64) *model.Builder[VolumeBackup] {
	return model.Query[VolumeBackup]().WhereRelationEq("service.environment.project", "team_id", teamID)
}
