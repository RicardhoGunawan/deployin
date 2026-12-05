package actions

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type Subject struct {
	Type string
	ID   string
}

func Audit(r *web.Request, teamID int64, action string, subject Subject, metadata map[string]any) error {
	entry := models.AuditLog{
		TeamID:    &teamID,
		Action:    action,
		IP:        new(r.IP()),
		UserAgent: new(r.UserAgent()),
	}
	if user := models.CurrentUser(r); user != nil {
		entry.UserID = &user.ID
	}
	if subject.Type != "" {
		entry.SubjectType, entry.SubjectID = &subject.Type, &subject.ID
	}
	if metadata != nil {
		entry.Metadata = &db.JSON[map[string]any]{V: metadata}
	}

	return model.Create(r, &entry)
}
