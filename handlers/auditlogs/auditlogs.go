package auditlogs

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type Filters struct {
	Action string `json:"action"`
	Page   int    `json:"page"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Action, rule.Max(100)),
		rule.Field(&f.Page, rule.Min(0), rule.Max(10000)),
	)
}

const perPage = 50

// Index shows the team's audit trail to the people who manage the team.
func Index(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	page := max(filters.Page, 1)

	query := model.Query[models.AuditLog]().WhereEq("team_id", m.TeamID)
	if filters.Action != "" {
		query = query.WhereLike("action", filters.Action+"%", false)
	}
	logs, err := query.With("user").Latest("id").Offset((page - 1) * perPage).Limit(perPage + 1).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	more := len(logs) > perPage
	if more {
		logs = logs[:perPage]
	}

	return inertia.Render("AuditLogs/Index", inertia.Props{"logs": logs, "filters": map[string]any{"action": filters.Action, "page": page}, "hasMore": more})
}
