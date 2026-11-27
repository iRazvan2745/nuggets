// Package hub adds nuggets' validation and worker API to a PocketBase app.
package hub

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	validation "github.com/pocketbase/ozzo-validation/v4"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/cron"

	"pkg.bar/nuggets/internal/version"
)

// Register binds the hub's hooks and routes to app.
func Register(app core.App) {
	app.OnRecordValidate("plans").BindFunc(validatePlan)

	r := newRelay()
	// workers get their plans pushed whenever plans or repositories change
	push := func(e *core.RecordEvent) error {
		r.pushPlans(e.App)
		return e.Next()
	}
	app.OnRecordAfterCreateSuccess("plans", "repositories").BindFunc(push)
	app.OnRecordAfterUpdateSuccess("plans", "repositories").BindFunc(push)
	app.OnRecordAfterDeleteSuccess("plans", "repositories").BindFunc(push)
	// streams are authenticated once, at connect: a deleted instance, or one whose token changed,
	// must be cut off before it gets more plans (which carry repository tokens)
	app.OnRecordAfterUpdateSuccess("instances").BindFunc(func(e *core.RecordEvent) error {
		if e.Record.Original().GetString("token") != e.Record.GetString("token") {
			r.drop(e.Record.Id)
		}
		return e.Next()
	})
	app.OnRecordAfterDeleteSuccess("instances").BindFunc(func(e *core.RecordEvent) error {
		r.drop(e.Record.Id)
		return e.Next()
	})

	// hub's local time, like plan schedules on workers; containers are UTC. Not 03:00, the plan form's
	// default schedule, so maintenance and verify don't compete with most snapshots.
	app.Cron().MustAdd("nuggetsHealth", "30 4 * * *", func() { r.healthAll(app) })
	app.Cron().MustAdd("nuggetsStuckRuns", "*/5 * * * *", func() { r.failStuckRuns(app) })

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		w := se.Router.Group("/api/worker")
		w.GET("/plans", workerPlans)
		w.POST("/runs", workerCreateRun)
		w.PATCH("/runs/{id}", workerUpdateRun)
		w.POST("/repositories/{id}/health", workerHealth)
		w.GET("/events", r.events)
		w.POST("/jobs/{id}", r.reply).Bind(apis.BodyLimit(0)) // downloads are as big as the files

		n := se.Router.Group("/api/nuggets")
		n.POST("/plans/{id}/snapshot", r.snapshotNow).Bind(apis.RequireSuperuserAuth())
		n.GET("/runs/{id}/files", r.files).Bind(apis.RequireSuperuserAuth())
		n.POST("/runs/{id}/stop", r.stopRun).Bind(apis.RequireSuperuserAuth())
		n.GET("/repositories/{id}/status", r.repositoryJob("check", time.Minute)).Bind(apis.RequireSuperuserAuth())
		n.POST("/repositories/{id}/init", r.repositoryJob("init", 2*time.Minute)).Bind(apis.RequireSuperuserAuth())
		n.POST("/repositories/{id}/health", r.healthNow).Bind(apis.RequireSuperuserAuth())
		n.POST("/runs/{id}/restore", r.restore).Bind(apis.RequireSuperuserAuth())
		n.GET("/schedule", r.schedule).Bind(apis.RequireSuperuserAuth())
		n.GET("/runs/{id}/download", r.download) // checks its own auth, see download
		n.GET("/version", func(e *core.RequestEvent) error {
			return e.JSON(http.StatusOK, map[string]string{"version": version.Version})
		}).Bind(apis.RequireSuperuserAuth())
		return se.Next()
	})
}

func validatePlan(e *core.RecordEvent) error {
	if _, err := cron.NewSchedule(e.Record.GetString("schedule")); err != nil {
		return validation.Errors{"schedule": validation.NewError("validation_invalid_cron", err.Error())}
	}
	// Absolute only: kopia resolves "" and relative paths against the worker's working directory,
	// and reads a leading "-" as one of its own flags.
	notAbs := func(p string) bool { return !strings.HasPrefix(p, "/") }
	if paths, err := stringList(e.Record, "paths"); err != nil || len(paths) == 0 || slices.ContainsFunc(paths, notAbs) {
		return validation.Errors{"paths": validation.NewError("validation_invalid_paths", "add at least one path; every path must be absolute, like /home/me")}
	}
	if ignore, err := stringList(e.Record, "ignore"); err != nil || slices.Contains(ignore, "") {
		return validation.Errors{"ignore": validation.NewError("validation_invalid_ignore", "ignore must be a list of non-blank patterns")}
	}
	return e.Next()
}

// stringList reads a JSON field holding a list of strings; unset is an empty list.
func stringList(r *core.Record, key string) ([]string, error) {
	var list []string
	if raw := r.GetString(key); raw != "" {
		return list, json.Unmarshal([]byte(raw), &list)
	}
	return list, nil
}
