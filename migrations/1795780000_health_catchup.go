package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// A repository's health is what a worker last found running maintenance, verify and storage stats on
// it (written raw by the hub, so it doesn't bump `updated`, which makes workers reconnect);
// verifyFilesPercent is how much of the data verify downloads and checks. A plan with catchUp runs
// once after its worker restarts if its schedule fired while the worker was down.
func init() {
	m.Register(func(app core.App) error {
		repositories, err := app.FindCollectionByNameOrId("repositories")
		if err != nil {
			return err
		}
		repositories.Fields.Add(
			&core.DateField{Name: "healthAt"},
			&core.TextField{Name: "healthError", Max: 20000},
			&core.NumberField{Name: "storedSize", OnlyInt: true, Min: types.Pointer(0.0)},
			&core.TextField{Name: "maintenanceOwner"},
			&core.NumberField{Name: "verifyFilesPercent", Min: types.Pointer(0.0), Max: types.Pointer(100.0)},
		)
		if err := app.Save(repositories); err != nil {
			return err
		}
		plans, err := app.FindCollectionByNameOrId("plans")
		if err != nil {
			return err
		}
		plans.Fields.Add(&core.BoolField{Name: "catchUp"})
		return app.Save(plans)
	}, func(app core.App) error {
		repositories, err := app.FindCollectionByNameOrId("repositories")
		if err != nil {
			return err
		}
		for _, f := range []string{"healthAt", "healthError", "storedSize", "maintenanceOwner", "verifyFilesPercent"} {
			repositories.Fields.RemoveByName(f)
		}
		if err := app.Save(repositories); err != nil {
			return err
		}
		plans, err := app.FindCollectionByNameOrId("plans")
		if err != nil {
			return err
		}
		plans.Fields.RemoveByName("catchUp")
		return app.Save(plans)
	})
}
