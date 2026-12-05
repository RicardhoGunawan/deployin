package models

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/crypt"
)

type ServiceStatus string

const (
	SourceImage   = "image"
	SourceGit     = "git"
	SourceCompose = "compose"
	// SourceDrop builds an uploaded zip of the code with its Dockerfile, like a git checkout.
	SourceDrop = "drop"
)

func (s *Service) IsCompose() bool {
	return s.SourceType == SourceCompose
}

func (s *Service) BuildsFromGit() bool {
	return s.SourceType == SourceGit
}

// Builds is true when deploys build an image from code (a git checkout or an uploaded zip) instead of pulling one.
func (s *Service) Builds() bool {
	return s.SourceType == SourceGit || s.SourceType == SourceDrop
}

const (
	ServiceCreated ServiceStatus = "created"
	ServiceRunning ServiceStatus = "running"
	ServiceStopped ServiceStatus = "stopped"
	ServiceFailed  ServiceStatus = "failed"
)

type Service struct {
	ID            uuid.UUID     `json:"id"`
	EnvironmentID uuid.UUID     `json:"environment_id"`
	Name          string        `json:"name"`
	Description   *string       `json:"description"`
	SourceType    string        `json:"source_type" db:",default"`
	Image         string        `json:"image"`
	InternalPort  *int64        `json:"internal_port"`
	StartCommand  *string       `json:"start_command"`
	CPULimit      *float64      `json:"cpu_limit" db:"cpu_limit"`
	MemoryLimitMB *int64        `json:"memory_limit_mb" db:"memory_limit_mb"`
	RestartPolicy string        `json:"restart_policy" db:",default"`
	Replicas      int64         `json:"replicas" db:",default"`
	Status        ServiceStatus `json:"status" db:",default"`
	ContainerName *string       `json:"container_name"`
	NeedsRedeploy bool          `json:"needs_redeploy" db:",default"`

	GitRepoURL        *string                  `json:"git_repo_url" db:"git_repo_url"`
	GitBranch         *string                  `json:"git_branch"`
	GitToken          *crypt.Encrypted[string] `json:"-"`
	GitProviderID     *uuid.UUID               `json:"git_provider_id"`
	GitHookID         *string                  `json:"git_hook_id"`
	BuildPath         string                   `json:"build_path" db:",default"`
	DockerfilePath    string                   `json:"dockerfile_path" db:",default"`
	HealthcheckPath   *string                  `json:"healthcheck_path"`
	PreDeployCommand  *string                  `json:"pre_deploy_command"`
	PostDeployCommand *string                  `json:"post_deploy_command"`
	AutoDeploy        bool                     `json:"auto_deploy" db:",default"`
	WebhookSecret     *crypt.Encrypted[string] `json:"-"`

	ComposeFile    *string    `json:"compose_file"`
	ServerID       *uuid.UUID `json:"server_id"`
	DatabaseEngine *string    `json:"database_engine"`
	VolumeName     *string    `json:"volume_name"`
	AppName        string     `json:"app_name" db:",default"`

	PreviewsEnabled bool       `json:"previews_enabled" db:",default"`
	PreviewOf       *uuid.UUID `json:"preview_of"`
	PRNumber        *int64     `json:"pr_number" db:"pr_number"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Environment *Environment       `json:"environment,omitzero" model:"belongs_to"`
	Server      *Server            `json:"server,omitzero" model:"belongs_to"`
	Domains     []Domain           `json:"domains,omitzero" model:"has_many"`
	EnvVars     []EnvVar           `json:"env_vars,omitzero" model:"has_many"`
	Redirects   []ServiceRedirect  `json:"redirects,omitzero" model:"has_many"`
	BasicAuths  []ServiceBasicAuth `json:"basic_auths,omitzero" model:"has_many"`
	Volumes     []ServiceVolume    `json:"volumes,omitzero" model:"has_many"`
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slug names the service's Docker resources, so it only holds characters Docker and Traefik accept...
// TechnicalName is what hostnames and container names come from: the name at creation, kept through renames.
func (s *Service) TechnicalName() string {
	if s.AppName != "" {
		return s.AppName
	}

	return s.Name
}

func (s *Service) Slug() string {
	slug := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(s.TechnicalName()), "-"), "-")
	if len(slug) > 30 {
		slug = strings.TrimRight(slug[:30], "-")
	}

	return slug + "-" + shortID(s.ID)
}

type DeploymentStatus string

const (
	DeploymentQueued    DeploymentStatus = "queued"
	DeploymentDeploying DeploymentStatus = "deploying"
	DeploymentSuccess   DeploymentStatus = "success"
	DeploymentBuilding  DeploymentStatus = "building"
	DeploymentFailed    DeploymentStatus = "failed"
	DeploymentCanceled  DeploymentStatus = "canceled"
)

var ActiveDeploymentStatuses = []DeploymentStatus{DeploymentQueued, DeploymentBuilding, DeploymentDeploying}

type Deployment struct {
	ID            uuid.UUID        `json:"id"`
	ServiceID     uuid.UUID        `json:"service_id"`
	TriggeredBy   *int64           `json:"triggered_by"`
	TriggerType   string           `json:"trigger_type"`
	Image         string           `json:"image"`
	CommitSHA     *string          `json:"commit_sha" db:"commit_sha"`
	CommitMessage *string          `json:"commit_message"`
	RollbackOf    *uuid.UUID       `json:"rollback_of"`
	ComposeFile   *string          `json:"-"`
	ContainerName *string          `json:"container_name"`
	Status        DeploymentStatus `json:"status"`
	Log           string           `json:"log" db:",default"`
	Error         *string          `json:"error"`
	StartedAt     *time.Time       `json:"started_at"`
	FinishedAt    *time.Time       `json:"finished_at"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`

	Service *Service `json:"service,omitzero" model:"belongs_to"`
}

func (d *Deployment) IsFinished() bool {
	return !slices.Contains(ActiveDeploymentStatuses, d.Status)
}

// Certificate providers for HTTPS domains; CertificateNone serves TLS with Traefik's default certificate.
const (
	CertificateLetsEncrypt = "letsencrypt"
	CertificateNone        = "none"
)

type Domain struct {
	ID              uuid.UUID `json:"id"`
	ServiceID       uuid.UUID `json:"service_id"`
	Host            string    `json:"host"`
	Port            *int64    `json:"port"`
	PathPrefix      string    `json:"path_prefix" db:",default"`
	InternalPath    string    `json:"internal_path" db:",default"`
	StripPath       bool      `json:"strip_path" db:",default"`
	CertificateType string    `json:"certificate_type" db:",default"`
	ComposeService  *string   `json:"compose_service"`
	WWWRedirect     bool      `json:"www_redirect" db:"www_redirect,default"`
	HTTPSEnabled    bool      `json:"https_enabled" db:"https_enabled"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`

	Service *Service `json:"service,omitzero" model:"belongs_to"`
}

type EnvVar struct {
	ID          int64                   `json:"id"`
	ServiceID   uuid.UUID               `json:"service_id"`
	Key         string                  `json:"key"`
	Value       crypt.Encrypted[string] `json:"-"`
	IsSecret    bool                    `json:"is_secret"`
	IsBuildTime bool                    `json:"is_build_time"`
	CreatedAt   time.Time               `json:"created_at"`
	UpdatedAt   time.Time               `json:"updated_at"`

	Service *Service `json:"service,omitzero" model:"belongs_to"`
}

// ImagePattern can't start with "-", so an image name is never read as a docker flag...
const ImagePattern = `^[a-z0-9][a-zA-Z0-9._/:@-]*$`

// BranchPattern can't start with "-", so a branch is never read as a git flag...
const BranchPattern = `^[A-Za-z0-9_][A-Za-z0-9._/-]*$`

// RelativePathPattern keeps build paths inside the cloned repository...
const RelativePathPattern = `^(\.|[A-Za-z0-9_][A-Za-z0-9._-]*(/[A-Za-z0-9_][A-Za-z0-9._-]*)*)$`

var RestartPolicies = []string{"no", "always", "unless-stopped", "on-failure"}

// shortID takes the random tail of a v7 UUID; its head is a timestamp that IDs made close together share...
// ReplicaNames names the containers of a deployment: the first is the service's ContainerName, which logs, the
// terminal and scheduled tasks use.
func (s *Service) ReplicaNames(first string) []string {
	names := []string{first}
	if _, isDatabase := s.Engine(); isDatabase {
		return names
	}
	for i := int64(2); i <= s.Replicas; i++ {
		names = append(names, fmt.Sprintf("%s-%d", first, i))
	}

	return names
}

// Hostname is the name other services of the environment reach this one by, such as "api" or "postgres".
func (s *Service) Hostname() string {
	host := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(s.TechnicalName()), "-"), "-")
	if len(host) > 50 {
		host = strings.TrimRight(host[:50], "-")
	}
	if host == "" {
		return "svc-" + shortID(s.ID)
	}

	return host
}

// NetworkName is the environment's private network: its services see each other there, and nothing else does.
func (s *Service) NetworkName() string {
	return "paas-env-" + s.EnvironmentID.String()
}

func shortID(id uuid.UUID) string {
	s := id.String()

	return s[len(s)-8:]
}

func (d *Deployment) Container(svc *Service) string {
	return svc.Slug() + "-" + shortID(d.ID)
}

func (d *Deployment) ImageTag(svc *Service) string {
	return "paas/" + svc.Slug() + ":" + shortID(d.ID)
}

// HasSource is false for an application created with only a name, until its source is chosen in General → Provider.
func (s *Service) HasSource() bool {
	return s.IsCompose() || s.Builds() || s.Image != ""
}
