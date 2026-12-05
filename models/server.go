package models

import (
	"time"
	"uuid"

	"go.laravel.com/crypt"
	"go.laravel.com/model"

	"app/remote"
)

type ServerStatus string

const (
	ServerPending     ServerStatus = "pending"
	ServerReady       ServerStatus = "ready"
	ServerUnreachable ServerStatus = "unreachable"
	ServerBootstrap   ServerStatus = "bootstrapping"
)

type Server struct {
	ID            uuid.UUID               `json:"id"`
	TeamID        int64                   `json:"team_id"`
	Name          string                  `json:"name"`
	Host          string                  `json:"host"`
	Port          int64                   `json:"port" db:",default"`
	Username      string                  `json:"username" db:",default"`
	PrivateKey    crypt.Encrypted[string] `json:"-"`
	PublicKey     string                  `json:"public_key"`
	HostKey       *string                 `json:"host_key"`
	Status        ServerStatus            `json:"status" db:",default"`
	DockerVersion *string                 `json:"docker_version"`
	Error         *string                 `json:"error"`
	LastSeenAt    *time.Time              `json:"last_seen_at"`
	CreatedAt     time.Time               `json:"created_at"`
	UpdatedAt     time.Time               `json:"updated_at"`

	Team *Team `json:"-" model:"belongs_to"`
}

func (s *Server) Target() remote.Target {
	t := remote.Target{Host: s.Host, Port: s.Port, User: s.Username, PrivateKey: s.PrivateKey.Value}
	if s.HostKey != nil {
		t.HostKey = *s.HostKey
	}

	return t
}

func TeamServers(teamID int64) *model.Builder[Server] {
	return model.Query[Server]().WhereEq("team_id", teamID)
}

// HostPatternSSH accepts hostnames and IPv4/IPv6 addresses, never anything starting with "-".
const HostPatternSSH = `^[A-Za-z0-9][A-Za-z0-9.:-]*$`

// UsernamePattern keeps SSH usernames to what useradd allows.
const UsernamePattern = `^[a-z_][a-z0-9_-]*$`
