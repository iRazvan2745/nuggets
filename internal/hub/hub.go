// Package hub adds nuggets' validation and worker API to a PocketBase app.
package hub

import (
	"encoding/json"
	"slices"

	validation "github.com/pocketbase/ozzo-validation/v4"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/cron"
)

// Register binds the hub's hooks and routes to app.
func Register(app core.App) {
	app.OnRecordValidate("plans").BindFunc(validatePlan)

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		w := se.Router.Group("/api/worker")
		w.GET("/plans", workerPlans)
		w.POST("/runs", workerCreateRun)
		return se.Next()
	})
}

func validatePlan(e *core.RecordEvent) error {
	if _, err := cron.NewSchedule(e.Record.GetString("schedule")); err != nil {
		return validation.Errors{"schedule": validation.NewError("validation_invalid_cron", err.Error())}
	}
	// kopia treats "" as the worker's working directory, so every path must be real text.
	if paths, err := stringList(e.Record, "paths"); err != nil || len(paths) == 0 || slices.Contains(paths, "") {
		return validation.Errors{"paths": validation.NewError("validation_invalid_paths", "add at least one path; paths can't be blank")}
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
