package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
)

type Role string

const (
	RoleOwner     Role = "owner"
	RoleAdmin     Role = "admin"
	RoleDeveloper Role = "developer"
	RoleViewer    Role = "viewer"
)

type Team struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	OwnerID   int64     `json:"owner_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Owner       *User        `json:"owner,omitzero" model:"belongs_to,foreign_key=owner_id"`
	Memberships []Membership `json:"memberships,omitzero" model:"has_many"`
}

type Membership struct {
	ID        int64     `json:"id"`
	TeamID    int64     `json:"team_id"`
	UserID    int64     `json:"user_id"`
	Role      Role      `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Team *Team `json:"team,omitzero" model:"belongs_to"`
	User *User `json:"user,omitzero" model:"belongs_to"`
}

func (Membership) TableName() string { return "team_user" }

// CurrentMembership returns the signed-in user's membership of the team they switched to, or of their first team;
// it only ever finds a team the user belongs to, which is what keeps every team-scoped query inside the user's teams.
func CurrentMembership(ctx context.Context) (*Membership, error) {
	user := CurrentUser(ctx)
	if user == nil {
		return nil, auth.ErrUnauthenticated
	}

	query := func() *model.Builder[Membership] {
		return model.Query[Membership]().With("team").WhereEq("user_id", user.ID)
	}
	if user.CurrentTeamID != nil {
		membership, err := query().WhereEq("team_id", *user.CurrentTeamID).First(ctx)
		if err == nil {
			return &membership, nil
		}
	}

	membership, err := query().OrderBy("id").First(ctx)
	if err != nil {
		return nil, err
	}

	return &membership, nil
}

func (m *Membership) CanManage() bool {
	return m.Role == RoleOwner || m.Role == RoleAdmin
}

var Roles = []string{string(RoleOwner), string(RoleAdmin), string(RoleDeveloper), string(RoleViewer)}

type Invitation struct {
	ID        int64     `json:"id"`
	TeamID    int64     `json:"team_id"`
	Email     string    `json:"email"`
	Role      Role      `json:"role"`
	TokenHash string    `json:"-"`
	InvitedBy int64     `json:"invited_by"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Team *Team `json:"team,omitzero" model:"belongs_to"`
}

func (Invitation) TableName() string { return "team_invitations" }

type APIToken struct {
	ID         int64      `json:"id"`
	UserID     int64      `json:"user_id"`
	TeamID     int64      `json:"team_id"`
	Name       string     `json:"name"`
	TokenHash  string     `json:"-"`
	LastUsedAt *time.Time `json:"last_used_at"`
	ExpiresAt  *time.Time `json:"expires_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
	Team *Team `json:"team,omitzero" model:"belongs_to"`
}

// HashToken is how invitation and API tokens are stored: a SHA-256 of a long random token is enough, and can be looked up.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}

func (m *Membership) CanOperate() bool {
	return m.Role != RoleViewer
}

// OperateResources lets every role except viewers deploy and change a team's resources.
func OperateResources(m *Membership) auth.Ability[User] {
	return func(_ context.Context, user *User) error {
		return auth.Allow(m.UserID == user.ID && m.CanOperate())
	}
}

// ManageTeam lets owners and admins change team-wide settings: servers, notifications, members and backups.
func ManageTeam(m *Membership) auth.Ability[User] {
	return func(_ context.Context, user *User) error {
		return auth.Allow(m.UserID == user.ID && m.CanManage())
	}
}

// ManagePlatform is for owners of the first team, the one setup created; the platform's own database holds every team's data.
func ManagePlatform(m *Membership) auth.Ability[User] {
	return func(ctx context.Context, user *User) error {
		first, err := model.Query[Team]().OrderBy("id").First(ctx)
		if err != nil {
			return err
		}

		return auth.Allow(m.UserID == user.ID && m.Role == RoleOwner && m.TeamID == first.ID)
	}
}
