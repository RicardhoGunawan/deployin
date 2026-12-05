package actions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/docker"
	"app/metrics"
	"app/models"
	"app/services"
)

const LocalServer = "local"

// CollectMetrics stores one raw sample per running service and one per host: this one, and every ready remote server.
// A remote server that can't be reached is skipped, which is what the "server offline" alert watches for.
func CollectMetrics(ctx context.Context) error {
	now := date.Now(ctx).UTC()

	if err := storeUsage(ctx, services.From(ctx).Docker, now); err != nil {
		return err
	}
	host, err := metrics.ReadHost(ctx, "/")
	if err != nil {
		return fmt.Errorf("reading host metrics: %w", err)
	}
	if err := storeHost(ctx, LocalServer, host, now); err != nil {
		return err
	}

	servers, err := model.Query[models.Server]().WhereEq("status", models.ServerReady).Get(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, server := range servers {
		if err := collectRemote(ctx, &server, now); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", server.Name, err))
		}
	}

	return errors.Join(errs...)
}

func collectRemote(ctx context.Context, server *models.Server, now time.Time) error {
	engine, err := ServerEngine(ctx, server)
	if err != nil {
		return err
	}
	if err := storeUsage(ctx, engine, now); err != nil {
		return err
	}

	output, err := services.From(ctx).Tunnels.Run(ctx, server.ID.String(), server.Target(), metrics.RemoteCommand)
	if err != nil {
		return err
	}
	if err := storeHost(ctx, server.ID.String(), metrics.RemoteHost(output), now); err != nil {
		return err
	}

	return model.Update(ctx, server, db.Values{"last_seen_at": now})
}

func storeUsage(ctx context.Context, engine docker.Engine, now time.Time) error {
	usage, err := engine.ServiceUsage(ctx)
	if err != nil {
		return fmt.Errorf("reading container stats: %w", err)
	}
	for serviceID, u := range usage {
		sample := models.MetricSample{
			TargetType: "service", TargetID: serviceID, Resolution: models.ResolutionRaw, TS: now,
			CPUPct: &u.CPUPct, MemBytes: &u.MemBytes, MemLimit: &u.MemLimit,
			NetRx: &u.NetRx, NetTx: &u.NetTx, BlkRead: &u.BlkRead, BlkWrite: &u.BlkWrite,
		}
		if err := model.Create(ctx, &sample); err != nil {
			return err
		}
	}

	return nil
}

func storeHost(ctx context.Context, target string, host metrics.Host, now time.Time) error {
	sample := models.MetricSample{
		TargetType: "server", TargetID: target, Resolution: models.ResolutionRaw, TS: now,
		CPUPct: host.CPUPct, MemBytes: host.MemBytes, MemLimit: host.MemLimit,
		DiskUsed: &host.DiskUsed, DiskTotal: &host.DiskTotal,
	}

	return model.Create(ctx, &sample)
}

// DownsampleMetrics averages finished minutes and hours, then applies retention: raw for a day, minutes for a week, hours for a month.
// Re-aggregating a finished period is a no-op, so missed runs catch up.
func DownsampleMetrics(ctx context.Context) error {
	now := date.Now(ctx).UTC()

	steps := []struct {
		from, to, unit string
		window         time.Duration
		cutoff         time.Time
	}{
		{models.ResolutionRaw, models.ResolutionMinute, "minute", 2 * time.Hour, now.Truncate(time.Minute)},
		{models.ResolutionMinute, models.ResolutionHour, "hour", 48 * time.Hour, now.Truncate(time.Hour)},
	}
	for _, step := range steps {
		if _, err := db.Exec(ctx, `
			insert into metric_samples (target_type, target_id, resolution, ts, cpu_pct, mem_bytes, mem_limit, net_rx, net_tx, blk_read, blk_write, disk_used, disk_total)
			select target_type, target_id, ?, date_trunc('`+step.unit+`', ts), avg(cpu_pct), avg(mem_bytes)::bigint, max(mem_limit),
				max(net_rx), max(net_tx), max(blk_read), max(blk_write), avg(disk_used)::bigint, max(disk_total)
			from metric_samples
			where resolution = ? and ts >= ? and ts < ?
			group by target_type, target_id, date_trunc('`+step.unit+`', ts)
			on conflict (target_type, target_id, resolution, ts) do nothing`,
			step.to, step.from, step.cutoff.Add(-step.window), step.cutoff,
		); err != nil {
			return fmt.Errorf("downsampling to %s: %w", step.to, err)
		}
	}

	retention := map[string]time.Duration{
		models.ResolutionRaw:    24 * time.Hour,
		models.ResolutionMinute: 7 * 24 * time.Hour,
		models.ResolutionHour:   30 * 24 * time.Hour,
	}
	for resolution, keep := range retention {
		if _, err := model.Query[models.MetricSample]().WhereEq("resolution", resolution).WhereLt("ts", now.Add(-keep)).Delete(ctx); err != nil {
			return err
		}
	}

	return nil
}

var ranges = map[string]struct {
	resolution string
	span       time.Duration
}{
	"1h":  {models.ResolutionRaw, time.Hour},
	"24h": {models.ResolutionMinute, 24 * time.Hour},
	"7d":  {models.ResolutionHour, 7 * 24 * time.Hour},
	"30d": {models.ResolutionHour, 30 * 24 * time.Hour},
}

// MetricSeries reads the samples of a target over a range: 1h, 24h, 7d or 30d.
func MetricSeries(ctx context.Context, targetType, targetID, rangeName string) ([]models.MetricSample, error) {
	r, ok := ranges[rangeName]
	if !ok {
		r = ranges["1h"]
	}

	return model.Query[models.MetricSample]().
		WhereEq("target_type", targetType).
		WhereEq("target_id", targetID).
		WhereEq("resolution", r.resolution).
		WhereGe("ts", date.Now(ctx).UTC().Add(-r.span)).
		OrderBy("ts").
		Get(ctx)
}
