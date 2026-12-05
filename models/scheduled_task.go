package models

import (
	"time"
	"uuid"

	"go.laravel.com/model"
)

type ScheduledTask struct {
	ID             int64      `json:"id"`
	ServiceID      uuid.UUID  `json:"service_id"`
	Name           string     `json:"name"`
	Cron           string     `json:"cron"`
	Command        string     `json:"command"`
	ComposeService *string    `json:"compose_service"`
	Enabled        bool       `json:"enabled"`
	LastRunAt      *time.Time `json:"last_run_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`

	Service *Service           `json:"service,omitzero" model:"belongs_to"`
	Runs    []ScheduledTaskRun `json:"runs,omitzero" model:"has_many"`
}

type ScheduledTaskRun struct {
	ID              int64      `json:"id"`
	ScheduledTaskID int64      `json:"scheduled_task_id"`
	TriggerType     string     `json:"trigger_type"`
	Status          string     `json:"status"`
	Output          *string    `json:"output"`
	StartedAt       *time.Time `json:"started_at"`
	FinishedAt      *time.Time `json:"finished_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`

	Task *ScheduledTask `json:"task,omitzero" model:"belongs_to,foreign_key=scheduled_task_id"`
}

const (
	TaskRunQueued  = "queued"
	TaskRunRunning = "running"
	TaskRunSuccess = "success"
	TaskRunFailed  = "failed"
)

func TeamScheduledTasks(teamID int64) *model.Builder[ScheduledTask] {
	return model.Query[ScheduledTask]().WhereRelationEq("service.environment.project", "team_id", teamID)
}
