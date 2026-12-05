package actions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/cron"
	"app/models"
)

const taskOutputLimit = 64 << 10

// StartTaskRun records a run and queues it.
func StartTaskRun(ctx context.Context, task *models.ScheduledTask, trigger string) (*models.ScheduledTaskRun, error) {
	run := models.ScheduledTaskRun{ScheduledTaskID: task.ID, TriggerType: trigger, Status: models.TaskRunQueued}
	if err := model.Create(ctx, &run); err != nil {
		return nil, err
	}
	if _, err := queue.Dispatch(ctx, RunScheduledTask{RunID: run.ID}); err != nil {
		return nil, err
	}

	return &run, nil
}

// RunDueScheduledTasks queues every enabled task whose cron matches the current minute, once per minute.
func RunDueScheduledTasks(ctx context.Context) error {
	now := date.Now(ctx).Truncate(time.Minute)

	tasks, err := model.Query[models.ScheduledTask]().WhereEq("enabled", true).Get(ctx)
	if err != nil {
		return err
	}

	var errs []error
	for _, task := range tasks {
		schedule, err := cron.Parse(task.Cron)
		if err != nil || !schedule.Matches(now) || (task.LastRunAt != nil && !task.LastRunAt.Before(now)) {
			continue
		}
		if err := model.Update(ctx, &task, db.Values{"last_run_at": now}); err != nil {
			return err
		}
		if _, err := StartTaskRun(ctx, &task, "schedule"); err != nil {
			errs = append(errs, fmt.Errorf("task %d: %w", task.ID, err))
		}
	}

	return errors.Join(errs...)
}

type RunScheduledTask struct {
	RunID int64 `json:"run_id"`
}

func (RunScheduledTask) JobName() string { return "scheduled-tasks.run" }

func (RunScheduledTask) JobOptions() queue.Options {
	return queue.Options{Timeout: 70 * time.Minute}
}

func (j RunScheduledTask) Handle(ctx context.Context) error {
	run, err := model.Find[models.ScheduledTaskRun](ctx, j.RunID)
	if err != nil {
		return err
	}
	if run.Status != models.TaskRunQueued {
		return nil
	}
	task, err := model.Query[models.ScheduledTask]().With("service").Find(ctx, run.ScheduledTaskID)
	if err != nil {
		return err
	}
	if err := model.Update(ctx, &run, db.Values{"status": models.TaskRunRunning, "started_at": date.Now(ctx)}); err != nil {
		return err
	}

	out := &limitedBuffer{limit: taskOutputLimit}
	status := models.TaskRunSuccess
	if err := execTask(ctx, &task, out); err != nil {
		status = models.TaskRunFailed
		fmt.Fprintf(out, "\n%v\n", err)
	}

	return model.Update(ctx, &run, db.Values{"status": status, "output": out.String(), "finished_at": date.Now(ctx)})
}

// execTask runs the command in the service's running container; the shell runs there, never on the host.
func execTask(ctx context.Context, task *models.ScheduledTask, out *limitedBuffer) error {
	svc := task.Service
	engine, err := EngineFor(ctx, svc)
	if err != nil {
		return err
	}
	if svc.IsCompose() {
		if task.ComposeService == nil {
			return errors.New("choose which compose service runs the task")
		}

		return engine.ComposeExec(ctx, svc.Slug(), *task.ComposeService, shell(task.Command), out)
	}
	if svc.ContainerName == nil {
		return ErrNotDeployed
	}

	return engine.Exec(ctx, *svc.ContainerName, shell(task.Command), out)
}

// limitedBuffer keeps the first limit bytes of output, so a chatty task can't fill the database.
type limitedBuffer struct {
	data      []byte
	limit     int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.limit - len(b.data); room > 0 {
		b.data = append(b.data, p[:min(room, len(p))]...)
	}
	if len(b.data) >= b.limit {
		b.truncated = true
	}

	return len(p), nil
}

func (b *limitedBuffer) String() string {
	if b.truncated {
		return string(b.data) + "\n… output truncated"
	}

	return string(b.data)
}
