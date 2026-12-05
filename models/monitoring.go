package models

import (
	"context"
	"time"
	"uuid"

	"go.laravel.com/crypt"
	"go.laravel.com/model"
)

type MetricSample struct {
	ID         int64     `json:"-"`
	TargetType string    `json:"-"`
	TargetID   string    `json:"-"`
	Resolution string    `json:"-"`
	TS         time.Time `json:"ts" db:"ts"`
	CPUPct     *float64  `json:"cpu_pct" db:"cpu_pct"`
	MemBytes   *int64    `json:"mem_bytes"`
	MemLimit   *int64    `json:"mem_limit"`
	NetRx      *int64    `json:"net_rx"`
	NetTx      *int64    `json:"net_tx"`
	BlkRead    *int64    `json:"blk_read"`
	BlkWrite   *int64    `json:"blk_write"`
	DiskUsed   *int64    `json:"disk_used"`
	DiskTotal  *int64    `json:"disk_total"`
}

const (
	ResolutionRaw    = "raw"
	ResolutionMinute = "1m"
	ResolutionHour   = "1h"
)

type ChannelType string

const (
	ChannelTelegram ChannelType = "telegram"
	ChannelDiscord  ChannelType = "discord"
	ChannelSlack    ChannelType = "slack"
	ChannelEmail    ChannelType = "email"
	ChannelWebhook  ChannelType = "webhook"
)

// ChannelTypes are the channels a team can add. Only Telegram is offered for now; the others still send if one exists.
var ChannelTypes = []string{
	string(ChannelTelegram),
	// string(ChannelDiscord),
	// string(ChannelSlack),
	// string(ChannelEmail),
	// string(ChannelWebhook),
}

// ChannelConfig holds whichever fields the channel's type needs: a bot token and chat for Telegram,
// a URL for Discord, Slack and webhooks, and an address for email.
type ChannelConfig struct {
	BotToken string `json:"bot_token,omitzero"`
	ChatID   string `json:"chat_id,omitzero"`
	URL      string `json:"url,omitzero"`
	Email    string `json:"email,omitzero"`
}

type NotificationChannel struct {
	ID        int64                          `json:"id"`
	TeamID    int64                          `json:"team_id"`
	Type      ChannelType                    `json:"type"`
	Name      string                         `json:"name"`
	Config    crypt.Encrypted[ChannelConfig] `json:"-"`
	Enabled   bool                           `json:"enabled" db:",default"`
	CreatedAt time.Time                      `json:"created_at"`
	UpdatedAt time.Time                      `json:"updated_at"`
}

type AlertMetric string

const (
	MetricCPU              AlertMetric = "cpu"
	MetricMemory           AlertMetric = "memory"
	MetricServiceDown      AlertMetric = "service_down"
	MetricDiskUsage        AlertMetric = "disk"
	MetricDeploymentFailed AlertMetric = "deployment_failed"
	MetricServerOffline    AlertMetric = "server_offline"
)

var AlertMetrics = []string{string(MetricCPU), string(MetricMemory), string(MetricServiceDown), string(MetricDiskUsage), string(MetricDeploymentFailed), string(MetricServerOffline)}

type AlertRule struct {
	ID              int64       `json:"id"`
	TeamID          int64       `json:"team_id"`
	Name            string      `json:"name"`
	Metric          AlertMetric `json:"metric"`
	ServiceID       *uuid.UUID  `json:"service_id"`
	Threshold       *float64    `json:"threshold"`
	DurationMinutes int64       `json:"duration_minutes" db:",default"`
	CooldownMinutes int64       `json:"cooldown_minutes" db:",default"`
	Enabled         bool        `json:"enabled" db:",default"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`

	Service *Service `json:"service,omitzero" model:"belongs_to"`
}

type AlertStatus string

const (
	AlertFiring   AlertStatus = "firing"
	AlertResolved AlertStatus = "resolved"
)

type Alert struct {
	ID         int64       `json:"id"`
	RuleID     int64       `json:"rule_id"`
	TargetID   string      `json:"target_id"`
	Status     AlertStatus `json:"status"`
	Message    string      `json:"message"`
	FiredAt    time.Time   `json:"fired_at"`
	NotifiedAt *time.Time  `json:"notified_at"`
	ResolvedAt *time.Time  `json:"resolved_at"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`

	Rule *AlertRule `json:"rule,omitzero" model:"belongs_to"`
}

func TeamChannels(teamID int64) *model.Builder[NotificationChannel] {
	return model.Query[NotificationChannel]().WhereEq("team_id", teamID)
}

func TeamAlertRules(teamID int64) *model.Builder[AlertRule] {
	return model.Query[AlertRule]().WhereEq("team_id", teamID)
}

// TeamOf finds the team that owns a service.
func TeamOf(ctx context.Context, svc *Service) (int64, error) {
	project, err := model.Query[Project]().WhereRelationEq("environments.services", "id", svc.ID).First(ctx)

	return project.TeamID, err
}
