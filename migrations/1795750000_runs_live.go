package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Runs exist while they happen: "pending" (asked for with snapshot now, not started yet) and
// "running", which have no finishedAt yet.
func init() {
	m.Register(func(app core.App) error {
		runs, err := app.FindCollectionByNameOrId("runs")
		if err != nil {
			return err
		}
		runs.Fields.GetByName("status").(*core.SelectField).Values = []string{"success", "failed", "pending", "running"}
		runs.Fields.GetByName("finishedAt").(*core.DateField).Required = false
		return app.Save(runs)
	}, func(app core.App) error {
		runs, err := app.FindCollectionByNameOrId("runs")
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery("DELETE FROM runs WHERE status IN ('pending', 'running')").Execute(); err != nil {
			return err
		}
		runs.Fields.GetByName("status").(*core.SelectField).Values = []string{"success", "failed"}
		runs.Fields.GetByName("finishedAt").(*core.DateField).Required = true
		return app.Save(runs)
	})
}
