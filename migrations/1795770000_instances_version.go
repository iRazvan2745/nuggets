package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// An instance's version is its worker's build, as it reported it when it last connected; empty for
// workers older than version reporting.
func init() {
	m.Register(func(app core.App) error {
		instances, err := app.FindCollectionByNameOrId("instances")
		if err != nil {
			return err
		}
		instances.Fields.Add(&core.TextField{Name: "version"})
		return app.Save(instances)
	}, func(app core.App) error {
		instances, err := app.FindCollectionByNameOrId("instances")
		if err != nil {
			return err
		}
		instances.Fields.RemoveByName("version")
		return app.Save(instances)
	})
}
