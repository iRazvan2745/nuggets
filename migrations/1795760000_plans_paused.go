package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// A paused plan keeps its settings and history but its schedule doesn't fire.
func init() {
	m.Register(func(app core.App) error {
		plans, err := app.FindCollectionByNameOrId("plans")
		if err != nil {
			return err
		}
		plans.Fields.Add(&core.BoolField{Name: "paused"})
		return app.Save(plans)
	}, func(app core.App) error {
		plans, err := app.FindCollectionByNameOrId("plans")
		if err != nil {
			return err
		}
		plans.Fields.RemoveByName("paused")
		return app.Save(plans)
	})
}
