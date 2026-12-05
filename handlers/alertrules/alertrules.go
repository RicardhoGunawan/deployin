package alertrules

import (
	"strconv"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type NewRule struct {
	Name            string     `json:"name"`
	Metric          string     `json:"metric"`
	ServiceID       *uuid.UUID `json:"service_id"`
	Threshold       *float64   `json:"threshold"`
	DurationMinutes int64      `json:"duration_minutes"`
	CooldownMinutes int64      `json:"cooldown_minutes"`
}

func (f *NewRule) Rules() validation.Rules {
	needsThreshold := f.Metric == string(models.MetricCPU) || f.Metric == string(models.MetricMemory) || f.Metric == string(models.MetricDiskUsage)

	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Metric, rule.Required, rule.In(models.AlertMetrics...)),
		rule.Field(&f.Threshold, rule.When(needsThreshold, rule.Required), rule.Between(0, 100)),
		rule.Field(&f.DurationMinutes, rule.Between(1, 1440)),
		rule.Field(&f.CooldownMinutes, rule.Between(0, 10080)),
	)
}

type Toggle struct {
	Enabled bool `json:"enabled"`
}

func (f *Toggle) Rules() validation.Rules { return validation.For(f) }

func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[NewRule]()
	if err != nil {
		return web.Fail(err)
	}
	if form.ServiceID != nil {
		if owned, err := models.TeamServices(m.TeamID).WhereEq("id", *form.ServiceID).Exists(r); err != nil || !owned {
			return web.Invalid("service_id", "Choose one of your team's services.")
		}
	}

	alertRule := models.AlertRule{
		TeamID:          m.TeamID,
		Name:            form.Name,
		Metric:          models.AlertMetric(form.Metric),
		ServiceID:       form.ServiceID,
		Threshold:       form.Threshold,
		DurationMinutes: max(form.DurationMinutes, 1),
		CooldownMinutes: form.CooldownMinutes,
	}
	if err := model.Create(r, &alertRule); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "alert_rule.created", subject(&alertRule), nil); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("notifications.index")
}

func Update(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}

	alertRule, err := models.TeamAlertRules(m.TeamID).FromRoute(r, "alert_rule")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[Toggle]()
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, &alertRule, db.Values{"enabled": form.Enabled}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("notifications.index")
}

func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}

	alertRule, err := models.TeamAlertRules(m.TeamID).FromRoute(r, "alert_rule")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &alertRule); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "alert_rule.deleted", subject(&alertRule), nil); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("notifications.index")
}

func subject(rule *models.AlertRule) actions.Subject {
	return actions.Subject{Type: "alert_rule", ID: strconv.FormatInt(rule.ID, 10)}
}
