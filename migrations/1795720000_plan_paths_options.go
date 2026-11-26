package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Compressors kopia accepts for --compression; "" on a plan means inherit kopia's default.
var compressors = []string{
	"none", "deflate-best-compression", "deflate-best-speed", "deflate-default",
	"gzip", "gzip-best-compression", "gzip-best-speed", "lz4",
	"pgzip", "pgzip-best-compression", "pgzip-best-speed",
	"s2-better", "s2-default", "s2-parallel-4", "s2-parallel-8",
	"zstd", "zstd-best-compression", "zstd-better-compression", "zstd-fastest",
}

// Plans snapshot several paths, and carry ignore rules, compression, error handling and before/after commands.
func init() {
	m.Register(func(app core.App) error {
		plans, err := app.FindCollectionByNameOrId("plans")
		if err != nil {
			return err
		}
		plans.Fields.Add(
			&core.JSONField{Name: "paths"},  // []string, validated in hub.validatePlan
			&core.JSONField{Name: "ignore"}, // []string of kopia ignore patterns
			&core.SelectField{Name: "compression", Values: compressors, MaxSelect: 1},
			&core.BoolField{Name: "ignoreFileErrors"},
			&core.BoolField{Name: "ignoreDirErrors"},
			&core.BoolField{Name: "oneFileSystem"},
			// shell commands the worker runs around each run, only if it opted in with ALLOW_COMMANDS
			&core.TextField{Name: "beforeCommand", Max: 5000},
			&core.TextField{Name: "afterCommand", Max: 5000},
		)
		if err := app.Save(plans); err != nil {
			return err
		}
		if _, err := app.DB().NewQuery("UPDATE plans SET paths = json_array(path), ignore = '[]'").Execute(); err != nil {
			return err
		}
		plans.Fields.RemoveByName("path")
		return app.Save(plans)
	}, func(app core.App) error {
		plans, err := app.FindCollectionByNameOrId("plans")
		if err != nil {
			return err
		}
		plans.Fields.Add(&core.TextField{Name: "path", Required: true})
		if err := app.Save(plans); err != nil {
			return err
		}
		if _, err := app.DB().NewQuery("UPDATE plans SET path = COALESCE(json_extract(paths, '$[0]'), '')").Execute(); err != nil {
			return err
		}
		for _, f := range []string{"paths", "ignore", "compression", "ignoreFileErrors", "ignoreDirErrors", "oneFileSystem", "beforeCommand", "afterCommand"} {
			plans.Fields.RemoveByName(f)
		}
		return app.Save(plans)
	})
}
