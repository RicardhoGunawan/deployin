package actions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// EvaluateAlerts fires an alert for each target that crosses a rule's threshold, and resolves the alerts whose targets recovered.
func EvaluateAlerts(ctx context.Context) error {
	rules, err := model.Query[models.AlertRule]().
		WhereEq("enabled", true).
		WhereNe("metric", models.MetricDeploymentFailed).
		Get(ctx)
	if err != nil {
		return err
	}

	for _, rule := range rules {
		firing, err := breaches(ctx, &rule)
		if err != nil {
			return fmt.Errorf("rule %d: %w", rule.ID, err)
		}
		if err := reconcile(ctx, &rule, firing); err != nil {
			return fmt.Errorf("rule %d: %w", rule.ID, err)
		}
	}

	return nil
}

// RecordDeploymentFailure notifies the rules that watch for failed deployments of the service.
func RecordDeploymentFailure(ctx context.Context, svc *models.Service, deployment *models.Deployment) error {
	teamID, err := models.TeamOf(ctx, svc)
	if err != nil {
		return err
	}

	rules, err := models.TeamAlertRules(teamID).
		WhereEq("enabled", true).
		WhereEq("metric", models.MetricDeploymentFailed).
		WhereGroup(func(q *model.Builder[models.AlertRule]) *model.Builder[models.AlertRule] {
			return q.WhereNull("service_id").OrWhereEq("service_id", svc.ID)
		}).
		Get(ctx)
	if err != nil || len(rules) == 0 {
		return err
	}

	now := date.Now(ctx)
	message := fmt.Sprintf("Deployment of %s failed: %s", svc.Name, deref(deployment.Error))
	for _, rule := range rules {
		alert := models.Alert{RuleID: rule.ID, TargetID: svc.ID.String(), Status: models.AlertResolved, Message: message, FiredAt: now, NotifiedAt: &now, ResolvedAt: &now}
		if err := model.Create(ctx, &alert); err != nil {
			return err
		}
	}

	return NotifyTeam(ctx, teamID, "Deployment failed", message)
}

// breaches returns a message for each target that breaks the rule right now.
func breaches(ctx context.Context, rule *models.AlertRule) (map[string]string, error) {
	now := date.Now(ctx).UTC()
	since := now.Add(-time.Duration(max(rule.DurationMinutes, 1)) * time.Minute)
	threshold := 0.0
	if rule.Threshold != nil {
		threshold = *rule.Threshold
	}

	switch rule.Metric {
	case models.MetricCPU, models.MetricMemory:
		services, err := watchedServices(ctx, rule)
		if err != nil {
			return nil, err
		}

		expression := "avg(cpu_pct)"
		if rule.Metric == models.MetricMemory {
			expression = "avg(mem_bytes::float / nullif(mem_limit, 0)) * 100"
		}

		type average struct {
			TargetID string   `db:"target_id"`
			Value    *float64 `db:"value"`
		}
		averages, err := db.Select[average](ctx,
			"select target_id, "+expression+" as value from metric_samples where target_type = 'service' and resolution = 'raw' and ts >= ? group by target_id",
			since)
		if err != nil {
			return nil, err
		}

		firing := map[string]string{}
		for _, a := range averages {
			if svc, ok := services[a.TargetID]; ok && a.Value != nil && *a.Value > threshold {
				firing[a.TargetID] = fmt.Sprintf("%s: %s averaged %.1f%% over %d minutes (threshold %.0f%%)", svc.Name, rule.Metric, *a.Value, rule.DurationMinutes, threshold)
			}
		}

		return firing, nil

	case models.MetricServiceDown:
		services, err := watchedServices(ctx, rule)
		if err != nil {
			return nil, err
		}

		// The collector samples only running containers, so a running service without a recent sample is down...
		sampled, err := model.Query[models.MetricSample]().
			WhereEq("target_type", "service").
			WhereEq("resolution", models.ResolutionRaw).
			WhereGe("ts", since).
			Distinct().
			Pluck[string](ctx, "target_id")
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, id := range sampled {
			seen[id] = true
		}

		firing := map[string]string{}
		for id, svc := range services {
			if svc.Status == models.ServiceRunning && !seen[id] {
				firing[id] = fmt.Sprintf("%s is down: no running container for %d minutes", svc.Name, rule.DurationMinutes)
			}
		}

		return firing, nil

	case models.MetricServerOffline:
		servers, err := models.TeamServers(rule.TeamID).WhereEq("status", models.ServerReady).Get(ctx)
		if err != nil {
			return nil, err
		}

		firing := map[string]string{}
		for _, server := range servers {
			if server.LastSeenAt == nil || server.LastSeenAt.Before(since) {
				firing[server.ID.String()] = fmt.Sprintf("Server %s (%s) hasn't answered for %d minutes", server.Name, server.Host, rule.DurationMinutes)
			}
		}

		return firing, nil

	case models.MetricDiskUsage:
		servers, err := models.TeamServers(rule.TeamID).Get(ctx)
		if err != nil {
			return nil, err
		}
		names := map[string]string{LocalServer: "this server"}
		for _, server := range servers {
			names[server.ID.String()] = server.Name
		}

		firing := map[string]string{}
		for target, name := range names {
			latest, err := model.Query[models.MetricSample]().
				WhereEq("target_type", "server").
				WhereEq("target_id", target).
				WhereEq("resolution", models.ResolutionRaw).
				Latest("ts").
				First(ctx)
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				continue
			}
			if err != nil {
				return nil, err
			}
			if latest.DiskUsed == nil || latest.DiskTotal == nil || *latest.DiskTotal == 0 {
				continue
			}
			if pct := 100 * float64(*latest.DiskUsed) / float64(*latest.DiskTotal); pct > threshold {
				firing[target] = fmt.Sprintf("Disk on %s is %.1f%% full (threshold %.0f%%)", name, pct, threshold)
			}
		}

		return firing, nil
	}

	return nil, nil
}

func watchedServices(ctx context.Context, rule *models.AlertRule) (map[string]models.Service, error) {
	query := models.TeamServices(rule.TeamID)
	if rule.ServiceID != nil {
		query = query.WhereEq("id", *rule.ServiceID)
	}

	services, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}

	byID := make(map[string]models.Service, len(services))
	for _, svc := range services {
		byID[svc.ID.String()] = svc
	}

	return byID, nil
}

// reconcile opens alerts for new breaches (unless one resolved within the cooldown) and resolves the rest.
func reconcile(ctx context.Context, rule *models.AlertRule, firing map[string]string) error {
	now := date.Now(ctx)

	open, err := model.Query[models.Alert]().WhereEq("rule_id", rule.ID).WhereEq("status", models.AlertFiring).Get(ctx)
	if err != nil {
		return err
	}
	isOpen := map[string]bool{}
	for _, alert := range open {
		isOpen[alert.TargetID] = true
		if _, still := firing[alert.TargetID]; still {
			continue
		}

		if err := model.Update(ctx, &alert, db.Values{"status": models.AlertResolved, "resolved_at": now}); err != nil {
			return err
		}
		notify(ctx, rule.TeamID, "Recovered: "+rule.Name, alert.Message)
	}

	for target, message := range firing {
		if isOpen[target] {
			continue
		}

		recent, err := model.Query[models.Alert]().
			WhereEq("rule_id", rule.ID).
			WhereEq("target_id", target).
			WhereGe("resolved_at", now.Add(-time.Duration(rule.CooldownMinutes)*time.Minute)).
			Exists(ctx)
		if err != nil {
			return err
		}
		if recent {
			continue
		}

		alert := models.Alert{RuleID: rule.ID, TargetID: target, Status: models.AlertFiring, Message: message, FiredAt: now, NotifiedAt: &now}
		if err := model.Create(ctx, &alert); err != nil {
			return err
		}
		notify(ctx, rule.TeamID, "Alert: "+rule.Name, message)
	}

	return nil
}

func notify(ctx context.Context, teamID int64, subject, text string) {
	if err := NotifyTeam(ctx, teamID, subject, text); err != nil {
		slog.WarnContext(ctx, "alert notification failed", "error", err)
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}
