package models

import (
	"time"
	"uuid"
)

// ServiceRedirect is a regex redirect Traefik applies to every domain of the service.
type ServiceRedirect struct {
	ID          int64     `json:"id"`
	ServiceID   uuid.UUID `json:"service_id"`
	Regex       string    `json:"regex"`
	Replacement string    `json:"replacement"`
	Permanent   bool      `json:"permanent"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Service     *Service  `json:"-" model:"belongs_to"`
}

// ServiceBasicAuth is a login Traefik asks for before passing requests to the service; only the bcrypt hash is kept.
type ServiceBasicAuth struct {
	ID           int64     `json:"id"`
	ServiceID    uuid.UUID `json:"service_id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Service      *Service  `json:"-" model:"belongs_to"`
}

// ServiceVolume is a named Docker volume mounted into the service's containers.
type ServiceVolume struct {
	ID        int64     `json:"id"`
	ServiceID uuid.UUID `json:"service_id"`
	Name      string    `json:"name"`
	MountPath string    `json:"mount_path"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Service   *Service  `json:"-" model:"belongs_to"`
}

// DockerName scopes the volume to its service, so no service can name its way into another's data.
func (v *ServiceVolume) DockerName(svc *Service) string {
	return "paas-" + svc.ID.String()[:8] + "-" + v.Name
}
