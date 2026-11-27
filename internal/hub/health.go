package hub

import (
	"errors"
	"net/http"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

// A health check runs on one worker whose plans use the repository (only those hold its credentials,
// and only they are connected with their nuggets@<instance> identity, which maintenance runs as):
// maintenance, which frees the space of expired snapshots, verify, and storage size. It can take
// hours, so the worker gets it as an event and reports back to /api/worker/repositories/{id}/health.

var errNoPlans = errors.New("no plan backs up to this repository yet")

// sendHealth asks the first connected instance whose plans use repo to check it, and returns that instance.
func (r *relay) sendHealth(app core.App, repo *core.Record) (string, error) {
	plans, err := app.FindRecordsByFilter("plans", "repository = {:r}", "created", 0, 0, dbx.Params{"r": repo.Id})
	if err != nil {
		return "", err
	}
	if len(plans) == 0 {
		return "", errNoPlans
	}
	ev := event{"health", map[string]any{"repository": repo.Id, "verifyFilesPercent": repo.GetFloat("verifyFilesPercent")}}
	for _, p := range plans {
		for _, inst := range p.GetStringSlice("instances") {
			if r.send(inst, ev) {
				return inst, nil
			}
		}
	}
	return "", errOffline
}

// healthAll checks every repository; the daily cron.
func (r *relay) healthAll(app core.App) {
	repos, err := app.FindAllRecords("repositories")
	if err != nil {
		app.Logger().Error("health check", "error", err)
		return
	}
	for _, repo := range repos {
		if _, err := r.sendHealth(app, repo); err != nil && !errors.Is(err, errNoPlans) {
			app.Logger().Warn("health check", "repository", repo.GetString("name"), "error", err)
		}
	}
}

// healthNow is "run now" on a repository's page; the results land on the repository when the worker is done.
func (r *relay) healthNow(e *core.RequestEvent) error {
	repo, err := e.App.FindRecordById("repositories", e.Request.PathValue("id"))
	if err != nil {
		return e.NotFoundError("repository not found", nil)
	}
	inst, err := r.sendHealth(e.App, repo)
	switch {
	case errors.Is(err, errNoPlans):
		return e.BadRequestError(err.Error(), nil)
	case errors.Is(err, errOffline):
		return e.Error(http.StatusServiceUnavailable, "no instance that backs up to this repository is online", nil)
	case err != nil:
		return err
	}
	name := inst
	if rec, err := e.App.FindRecordById("instances", inst); err == nil {
		name = rec.GetString("name")
	}
	return e.JSON(http.StatusAccepted, map[string]string{"instance": name})
}

// workerHealth stores a worker's health check of a repository its plans use.
func workerHealth(e *core.RequestEvent) error {
	inst, err := authInstance(e)
	if err != nil {
		return err
	}
	repo := e.Request.PathValue("id")
	if p, _ := e.App.FindFirstRecordByFilter("plans", "repository = {:r} && instances.id ?= {:i}",
		dbx.Params{"r": repo, "i": inst.Id}); p == nil {
		return e.NotFoundError("repository not found", nil)
	}
	var body struct {
		Error            string `json:"error"`
		MaintenanceOwner string `json:"maintenanceOwner"`
		StoredSize       int64  `json:"storedSize"`
	}
	if err := e.BindBody(&body); err != nil {
		return e.BadRequestError("invalid body", err)
	}
	if len(body.Error) > 20000 {
		body.Error = body.Error[:20000]
	}
	set := dbx.Params{"healthAt": types.NowDateTime().String(), "healthError": body.Error, "maintenanceOwner": body.MaintenanceOwner}
	if body.StoredSize > 0 { // 0: measuring failed; keep the last size
		set["storedSize"] = body.StoredSize
	}
	// raw, like the heartbeat: a saved repository bumps `updated`, which makes every worker reconnect
	if _, err := e.App.NonconcurrentDB().Update("repositories", set, dbx.HashExp{"id": repo}).Execute(); err != nil {
		return err
	}
	return e.NoContent(http.StatusOK)
}

// stuckAfter is how long a running run may go without an update. Workers update a run as each step
// starts and ends and every 2s of a snapshot's progress; the quietest step is a command, up to 5 min.
const stuckAfter = 15 * time.Minute

// failStuckRuns fails runs whose connected worker stopped reporting them: it gave up while the hub was
// down. A run on an offline instance may still finish and report when it reconnects, so it's left alone.
func (r *relay) failStuckRuns(app core.App) {
	runs, err := app.FindRecordsByFilter("runs", "status = 'running' && updated < {:cutoff}", "", 0, 0,
		dbx.Params{"cutoff": types.NowDateTime().Add(-stuckAfter).String()})
	if err != nil {
		app.Logger().Error("stuck runs", "error", err)
		return
	}
	for _, run := range runs {
		if !r.connected(run.GetString("instance")) {
			continue
		}
		run.Set("status", "failed")
		run.Set("error", "the worker stopped reporting this run; it may have finished, see the worker log")
		run.Set("finishedAt", types.NowDateTime())
		if err := app.Save(run); err != nil {
			app.Logger().Error("stuck runs", "run", run.Id, "error", err)
		}
	}
}
