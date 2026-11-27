package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"pkg.bar/nuggets/internal/worker"
)

func main() {
	hub, token, stateDir := os.Getenv("HUB_URL"), os.Getenv("TOKEN"), os.Getenv("STATE_DIR")
	if hub == "" || token == "" {
		log.Fatal("HUB_URL and TOKEN must be set")
	}
	if stateDir == "" {
		stateDir = "worker-state"
	}

	w, err := worker.New(&worker.Client{BaseURL: hub, Token: token}, stateDir)
	if err != nil {
		log.Fatal(err)
	}
	// Plans' before/after commands run as this process's user, so the machine's owner must opt in.
	w.AllowCommands = os.Getenv("ALLOW_COMMANDS") == "true"
	if w.AllowCommands {
		log.Println("plan commands enabled (ALLOW_COMMANDS=true)")
	}

	// Restores from the dashboard write here, each into a new folder; unset, only downloads work.
	w.RestoreDir = os.Getenv("RESTORE_DIR")
	if w.RestoreDir != "" {
		log.Println("restores go to", w.RestoreDir)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	w.Run(ctx)
}
