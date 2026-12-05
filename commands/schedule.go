package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/actions"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Call("collect-metrics", actions.CollectMetrics).EveryThirtySeconds().WithoutOverlapping().OnOneRunner()
	s.Call("downsample-metrics", actions.DownsampleMetrics).EveryMinute().WithoutOverlapping().OnOneRunner()
	s.Call("evaluate-alerts", actions.EvaluateAlerts).EveryMinute().WithoutOverlapping().OnOneRunner()
	s.Call("run-due-backups", actions.RunDueBackups).EveryMinute().WithoutOverlapping().OnOneRunner()
	s.Call("run-volume-backups", actions.RunDueVolumeBackups).EveryMinute().OnOneRunner()
	s.Call("run-scheduled-tasks", actions.RunDueScheduledTasks).EveryMinute().OnOneRunner()
	s.Call("detect-public-ip", actions.DetectPublicIP).EveryMinute().WithoutOverlapping().OnOneRunner()
	s.Call("check-panel-update", actions.CheckPanelUpdate).Hourly().OnOneRunner()
	s.Call("backup-platform", actions.BackupPlatform).DailyAt("03:00").OnOneRunner()
}
