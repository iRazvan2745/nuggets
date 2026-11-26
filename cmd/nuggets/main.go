package main

import (
	"log"
	"os"
	"strings"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/plugins/migratecmd"

	"pkg.bar/nuggets/internal/hub"
	_ "pkg.bar/nuggets/migrations"
)

func main() {
	// fixed relative dir so `go run` and the built binary share one database
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: "pb_data"})

	// collection changes made in the dashboard during `go run` are written to ./migrations
	isGoRun := strings.HasPrefix(os.Args[0], os.TempDir())
	migratecmd.MustRegister(app, app.RootCmd, migratecmd.Config{Automigrate: isGoRun})

	hub.Register(app)

	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}
