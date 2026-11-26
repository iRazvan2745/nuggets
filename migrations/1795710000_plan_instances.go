package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Plans can run on several instances; each run records which instance ran it.
func init() {
	m.Register(func(app core.App) error {
		instances, err := app.FindCollectionByNameOrId("instances")
		if err != nil {
			return err
		}
		runs, err := app.FindCollectionByNameOrId("runs")
		if err != nil {
			return err
		}
		// Not required so old rows stay valid; cascade keeps "delete instance deletes its history".
		runs.Fields.Add(&core.RelationField{Name: "instance", CollectionId: instances.Id, MaxSelect: 1, CascadeDelete: true})
		if err := app.Save(runs); err != nil {
			return err
		}
		// Backfill while plans.instance is still a plain id.
		if _, err := app.DB().NewQuery("UPDATE runs SET instance = (SELECT instance FROM plans WHERE plans.id = runs.plan)").Execute(); err != nil {
			return err
		}

		plans, err := app.FindCollectionByNameOrId("plans")
		if err != nil {
			return err
		}
		// Single -> multiple and the rename go in separate saves: the column conversion works by field name.
		plans.Fields.GetByName("instance").(*core.RelationField).MaxSelect = 999
		if err := app.Save(plans); err != nil {
			return err
		}
		plans.Fields.GetByName("instance").SetName("instances")
		return app.Save(plans)
	}, func(app core.App) error {
		plans, err := app.FindCollectionByNameOrId("plans")
		if err != nil {
			return err
		}
		plans.Fields.GetByName("instances").SetName("instance")
		if err := app.Save(plans); err != nil {
			return err
		}
		plans.Fields.GetByName("instance").(*core.RelationField).MaxSelect = 1
		if err := app.Save(plans); err != nil {
			return err
		}
		runs, err := app.FindCollectionByNameOrId("runs")
		if err != nil {
			return err
		}
		runs.Fields.RemoveByName("instance")
		return app.Save(runs)
	})
}
