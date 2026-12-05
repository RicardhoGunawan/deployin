package models

import (
	"go.laravel.com/crypt"
	"time"
	"uuid"

	"go.laravel.com/model"
)

type Project struct {
	ID          uuid.UUID `json:"id"`
	TeamID      int64     `json:"team_id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	Team         *Team         `json:"team,omitzero" model:"belongs_to"`
	Environments []Environment `json:"environments,omitzero" model:"has_many"`
}

type Environment struct {
	ID        uuid.UUID `json:"id"`
	ProjectID uuid.UUID `json:"project_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Project       *Project       `json:"project,omitzero" model:"belongs_to"`
	Services      []Service      `json:"services,omitzero" model:"has_many"`
	SharedEnvVars []SharedEnvVar `json:"shared_env_vars,omitzero" model:"has_many"`
}

// The Team* queries scope every lookup to one team, so a record of another team answers 404...

func TeamProjects(teamID int64) *model.Builder[Project] {
	return model.Query[Project]().WhereEq("team_id", teamID)
}

func TeamEnvironments(teamID int64) *model.Builder[Environment] {
	return model.Query[Environment]().WhereRelationEq("project", "team_id", teamID)
}

func TeamServices(teamID int64) *model.Builder[Service] {
	return model.Query[Service]().WhereRelationEq("environment.project", "team_id", teamID)
}

func TeamDeployments(teamID int64) *model.Builder[Deployment] {
	return model.Query[Deployment]().WhereRelationEq("service.environment.project", "team_id", teamID)
}

func TeamDomains(teamID int64) *model.Builder[Domain] {
	return model.Query[Domain]().WhereRelationEq("service.environment.project", "team_id", teamID)
}

func TeamServiceRedirects(teamID int64) *model.Builder[ServiceRedirect] {
	return model.Query[ServiceRedirect]().WhereRelationEq("service.environment.project", "team_id", teamID)
}

func TeamServiceBasicAuths(teamID int64) *model.Builder[ServiceBasicAuth] {
	return model.Query[ServiceBasicAuth]().WhereRelationEq("service.environment.project", "team_id", teamID)
}

func TeamServiceVolumes(teamID int64) *model.Builder[ServiceVolume] {
	return model.Query[ServiceVolume]().WhereRelationEq("service.environment.project", "team_id", teamID)
}

func TeamEnvVars(teamID int64) *model.Builder[EnvVar] {
	return model.Query[EnvVar]().WhereRelationEq("service.environment.project", "team_id", teamID)
}

// SharedEnvVar is a variable every service of the environment gets; a service's own variable of the same key wins.
type SharedEnvVar struct {
	ID            int64                   `json:"id"`
	EnvironmentID uuid.UUID               `json:"environment_id"`
	Key           string                  `json:"key"`
	Value         crypt.Encrypted[string] `json:"-"`
	IsSecret      bool                    `json:"is_secret"`
	CreatedAt     time.Time               `json:"created_at"`
	UpdatedAt     time.Time               `json:"updated_at"`

	Environment *Environment `json:"environment,omitzero" model:"belongs_to"`
}

func TeamSharedEnvVars(teamID int64) *model.Builder[SharedEnvVar] {
	return model.Query[SharedEnvVar]().WhereRelationEq("environment.project", "team_id", teamID)
}
