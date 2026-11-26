package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Run history pages filter by plan or instance, newest first; runs are never deleted, so index them.
func init() {
	m.Register(func(app core.App) error {
		runs, err := app.FindCollectionByNameOrId("runs")
		if err != nil {
			return err
		}
		runs.AddIndex("idx_runs_plan_startedAt", false, "`plan`, `startedAt`", "")
		runs.AddIndex("idx_runs_instance_startedAt", false, "`instance`, `startedAt`", "")
		return app.Save(runs)
	}, func(app core.App) error {
		runs, err := app.FindCollectionByNameOrId("runs")
		if err != nil {
			return err
		}
		runs.RemoveIndex("idx_runs_plan_startedAt")
		runs.RemoveIndex("idx_runs_instance_startedAt")
		return app.Save(runs)
	})
}
