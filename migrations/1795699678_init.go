package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// All rules stay nil (superuser only). Workers talk to the /api/worker routes in cmd/nuggets.
func init() {
	m.Register(func(app core.App) error {
		instances := core.NewBaseCollection("instances")
		instances.Fields.Add(
			&core.TextField{Name: "name", Required: true},
			&core.TextField{Name: "token", Required: true, AutogeneratePattern: "[a-zA-Z0-9]{40}"},
			&core.DateField{Name: "lastHealthCheckAt"},
		)
		instances.AddIndex("idx_instances_token", true, "token", "")
		withTimestamps(instances)
		if err := app.Save(instances); err != nil {
			return err
		}

		repositories := core.NewBaseCollection("repositories")
		repositories.Fields.Add(
			&core.TextField{Name: "name", Required: true},
			// output of `kopia repository status -t -s`: storage config + password
			&core.TextField{Name: "connectToken", Required: true, Max: 20000},
		)
		withTimestamps(repositories)
		if err := app.Save(repositories); err != nil {
			return err
		}

		plans := core.NewBaseCollection("plans")
		plans.Fields.Add(
			&core.TextField{Name: "name", Required: true},
			&core.RelationField{Name: "instance", CollectionId: instances.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.RelationField{Name: "repository", CollectionId: repositories.Id, MaxSelect: 1, Required: true},
			&core.TextField{Name: "path", Required: true},
			&core.TextField{Name: "schedule", Required: true}, // cron, validated in hub.validatePlan
			&core.NumberField{Name: "keepLatest", OnlyInt: true, Min: types.Pointer(0.0)},
			&core.NumberField{Name: "keepHourly", OnlyInt: true, Min: types.Pointer(0.0)},
			&core.NumberField{Name: "keepDaily", OnlyInt: true, Min: types.Pointer(0.0)},
			&core.NumberField{Name: "keepWeekly", OnlyInt: true, Min: types.Pointer(0.0)},
			&core.NumberField{Name: "keepMonthly", OnlyInt: true, Min: types.Pointer(0.0)},
			&core.NumberField{Name: "keepAnnual", OnlyInt: true, Min: types.Pointer(0.0)},
		)
		withTimestamps(plans)
		if err := app.Save(plans); err != nil {
			return err
		}

		runs := core.NewBaseCollection("runs")
		runs.Fields.Add(
			&core.RelationField{Name: "plan", CollectionId: plans.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.SelectField{Name: "status", Values: []string{"success", "failed"}, MaxSelect: 1, Required: true},
			&core.TextField{Name: "snapshotId"},
			&core.TextField{Name: "error", Max: 20000},
			&core.DateField{Name: "startedAt", Required: true},
			&core.DateField{Name: "finishedAt", Required: true},
		)
		withTimestamps(runs)
		return app.Save(runs)
	}, func(app core.App) error {
		for _, name := range []string{"runs", "plans", "repositories", "instances"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			if err := app.Delete(c); err != nil {
				return err
			}
		}
		return nil
	})
}

func withTimestamps(c *core.Collection) {
	c.Fields.Add(
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
}
