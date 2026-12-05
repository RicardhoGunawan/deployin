package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/process"
	"go.laravel.com/processtest"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestScheduledTasksAreValidatedAndScopedToTheTeam(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	path := "/services/" + service.ID.String() + "/scheduled-tasks"

	client.ActingAs(member.User).Post(path, url.Values{"name": {"x"}, "cron": {"61 * * * *"}, "command": {"echo"}}).AssertInvalid("cron")
	client.ActingAs(member.User).Post(path, url.Values{"name": {"clean"}, "cron": {"*/5 * * * *"}, "command": {"php artisan clean"}, "enabled": {"1"}}).
		AssertRedirect("/services/" + service.ID.String())
	client.AssertDatabaseHas("scheduled_tasks", db.Values{"service_id": service.ID, "cron": "*/5 * * * *", "enabled": true})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "scheduled_task.created"})

	task, err := model.Query[models.ScheduledTask]().WhereEq("service_id", service.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	other := client.Create(factories.Membership)
	client.ActingAs(other.User).Delete("/scheduled-tasks/" + strconvID(task.ID)).AssertNotFound()
	client.ActingAs(other.User).Post("/scheduled-tasks/"+strconvID(task.ID)+"/runs", nil).AssertNotFound()

	viewer := client.Create(factories.Membership.State(factories.Role(models.RoleViewer)), func(m *models.Membership) { m.TeamID = member.TeamID })
	client.ActingAs(viewer.User).Post(path, url.Values{"name": {"x"}, "cron": {"* * * * *"}, "command": {"id"}}).AssertForbidden()
}

func TestDueTasksRunOncePerMinuteInsideTheContainerAndKeepTheirOutput(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	processes := processtest.New(client).Respond("docker exec *", processtest.Result{Output: "cleaned 3 files"})
	service := client.Create(factories.Service.State(factories.Deployed))
	due := models.ScheduledTask{ServiceID: service.ID, Name: "clean", Cron: "*/5 * * * *", Command: "rm -rf /tmp/cache && echo done", Enabled: true}
	notDue := models.ScheduledTask{ServiceID: service.ID, Name: "nightly", Cron: "0 3 * * *", Command: "true", Enabled: true}
	disabled := models.ScheduledTask{ServiceID: service.ID, Name: "off", Cron: "* * * * *", Command: "true"}
	for _, task := range []*models.ScheduledTask{&due, &notDue, &disabled} {
		if err := model.Create(client.Context(), task); err != nil {
			t.Fatal(err)
		}
	}

	client.TravelTo(time.Date(2026, 12, 4, 10, 15, 5, 0, time.UTC))
	for range 2 {
		if err := actions.RunDueScheduledTasks(client.Context()); err != nil {
			t.Fatal(err)
		}
	}
	queued.AssertPushedTimes[actions.RunScheduledTask](1)

	run, err := model.Query[models.ScheduledTaskRun]().WhereEq("scheduled_task_id", due.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.Attempt(actions.RunScheduledTask{RunID: run.ID}).AssertSucceeded()
	client.AssertDatabaseHas("scheduled_task_runs", db.Values{"id": run.ID, "status": "success", "output": "cleaned 3 files"})
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		return cmd.Program == "docker" && strings.Join(cmd.Args, " ") == "exec "+*service.ContainerName+" sh -c "+due.Command
	})
}

func TestAFailedTaskRunIsMarkedFailed(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	processtest.New(client).Respond("docker exec *", processtest.Result{ExitCode: 1, Output: "boom"})
	service := client.Create(factories.Service.State(factories.Deployed))
	task := models.ScheduledTask{ServiceID: service.ID, Name: "x", Cron: "* * * * *", Command: "false", Enabled: true}
	if err := model.Create(client.Context(), &task); err != nil {
		t.Fatal(err)
	}

	run, err := actions.StartTaskRun(client.Context(), &task, "manual")
	if err != nil {
		t.Fatal(err)
	}
	client.Attempt(actions.RunScheduledTask{RunID: run.ID}).AssertSucceeded()
	client.AssertDatabaseHas("scheduled_task_runs", db.Values{"id": run.ID, "status": "failed"})
}

func strconvID(id int64) string { return strconv.FormatInt(id, 10) }
