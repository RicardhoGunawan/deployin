package models

import (
	"time"

	"go.laravel.com/db"
)

type AuditLog struct {
	ID          int64                    `json:"id"`
	TeamID      *int64                   `json:"team_id"`
	UserID      *int64                   `json:"user_id"`
	Action      string                   `json:"action"`
	SubjectType *string                  `json:"subject_type"`
	SubjectID   *string                  `json:"subject_id"`
	Metadata    *db.JSON[map[string]any] `json:"metadata"`
	IP          *string                  `json:"ip" db:"ip"`
	UserAgent   *string                  `json:"user_agent"`
	CreatedAt   time.Time                `json:"created_at"`
	UpdatedAt   time.Time                `json:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}
