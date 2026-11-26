package main

import (
	"log"
	"os"
	"strings"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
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

	// the admin UI (cmd/web, built with `mise build`) is a SPA: unknown paths get index.html
	var publicDir string
	app.RootCmd.PersistentFlags().StringVar(&publicDir, "publicDir", "cmd/web/build", "directory with the built admin UI")
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/{path...}", apis.Static(os.DirFS(publicDir), true))
		return se.Next()
	})

	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}
