package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// Snapshot stats from kopia, for the instance page's usage chart. 0 on failed and older runs.
func init() {
	m.Register(func(app core.App) error {
		runs, err := app.FindCollectionByNameOrId("runs")
		if err != nil {
			return err
		}
		runs.Fields.Add(
			&core.NumberField{Name: "size", OnlyInt: true, Min: types.Pointer(0.0)},
			&core.NumberField{Name: "fileCount", OnlyInt: true, Min: types.Pointer(0.0)},
		)
		return app.Save(runs)
	}, func(app core.App) error {
		runs, err := app.FindCollectionByNameOrId("runs")
		if err != nil {
			return err
		}
		runs.Fields.RemoveByName("size")
		runs.Fields.RemoveByName("fileCount")
		return app.Save(runs)
	})
}
