package hub

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

// authInstance resolves the calling instance from its bearer token.
func authInstance(e *core.RequestEvent) (*core.Record, error) {
	token, ok := strings.CutPrefix(e.Request.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" {
		return nil, e.UnauthorizedError("missing token", nil)
	}
	inst, err := e.App.FindFirstRecordByData("instances", "token", token)
	if err != nil {
		return nil, e.UnauthorizedError("invalid token", nil)
	}
	return inst, nil
}

// workerPlans returns the instance's plans; polling it is the health check.
// shortcut: only workers from before the event stream poll this; drop it once all are upgraded.
func workerPlans(e *core.RequestEvent) error {
	inst, err := authInstance(e)
	if err != nil {
		return err
	}
	if err := heartbeat(e.App, inst.Id); err != nil {
		return err
	}
	plans, err := instancePlans(e.App, inst.Id)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, plans)
}

// heartbeat marks an instance as seen now.
func heartbeat(app core.App, instance string) error {
	// raw update so the heartbeat doesn't bump `updated` or fire record hooks
	_, err := app.NonconcurrentDB().Update("instances",
		dbx.Params{"lastHealthCheckAt": types.NowDateTime().String()},
		dbx.HashExp{"id": instance}).Execute()
	return err
}

// instancePlans is what a worker runs: its plans with their repository expanded.
func instancePlans(app core.App, instance string) ([]*core.Record, error) {
	plans, err := app.FindRecordsByFilter("plans", "instances.id ?= {:id}", "", 0, 0, dbx.Params{"id": instance})
	if err != nil {
		return nil, err
	}
	if errs := app.ExpandRecords(plans, []string{"repository"}, nil); len(errs) > 0 {
		return nil, fmt.Errorf("expand repository: %v", errs)
	}
	// shortcut: workers from before multi-path plans read `path`, and kopia turns "" into their cwd;
	// serve the first path to them until every worker is upgraded, then drop this.
	for _, p := range plans {
		if paths, _ := stringList(p, "paths"); len(paths) > 0 {
			p.WithCustomData(true).Set("path", paths[0])
		}
	}
	return plans, nil
}

// runBody is a run as a worker reports it, when it starts, after each step, and when it ends.
type runBody struct {
	Plan       string          `json:"plan"`
	Status     string          `json:"status"`
	SnapshotID string          `json:"snapshotId"`
	Size       int64           `json:"size"`
	FileCount  int64           `json:"fileCount"`
	Error      string          `json:"error"`
	StartedAt  string          `json:"startedAt"`
	FinishedAt string          `json:"finishedAt"`
	Steps      json.RawMessage `json:"steps"`
}

// set copies a worker's report onto run; only the hub creates "pending" runs.
func (b runBody) set(e *core.RequestEvent, run *core.Record) error {
	switch {
	case b.Status != "running" && b.Status != "success" && b.Status != "failed":
		return e.BadRequestError("invalid run status", nil)
	case b.Status != "running" && b.FinishedAt == "":
		return e.BadRequestError("a finished run needs finishedAt", nil)
	}
	run.Set("status", b.Status)
	run.Set("snapshotId", b.SnapshotID)
	run.Set("size", b.Size)
	run.Set("fileCount", b.FileCount)
	run.Set("error", b.Error)
	run.Set("startedAt", b.StartedAt)
	run.Set("finishedAt", b.FinishedAt)
	if len(b.Steps) > 0 {
		run.Set("steps", types.JSONRaw(b.Steps))
	}
	if err := e.App.Save(run); err != nil {
		return e.BadRequestError("invalid run", err)
	}
	return e.JSON(http.StatusOK, run)
}

// workerCreateRun records a run, finished or just started, only for a plan assigned to the calling instance.
func workerCreateRun(e *core.RequestEvent) error {
	inst, err := authInstance(e)
	if err != nil {
		return err
	}
	var body runBody
	if err := e.BindBody(&body); err != nil {
		return e.BadRequestError("invalid body", err)
	}
	plan, err := e.App.FindRecordById("plans", body.Plan)
	if err != nil || !slices.Contains(plan.GetStringSlice("instances"), inst.Id) {
		return e.NotFoundError("plan not found", nil)
	}
	runs, err := e.App.FindCollectionByNameOrId("runs")
	if err != nil {
		return err
	}
	run := core.NewRecord(runs)
	run.Set("plan", plan.Id)
	run.Set("instance", inst.Id)
	return body.set(e, run)
}

// workerUpdateRun moves one of the calling instance's unfinished runs along: started, a step done, finished.
func workerUpdateRun(e *core.RequestEvent) error {
	inst, err := authInstance(e)
	if err != nil {
		return err
	}
	run, err := e.App.FindRecordById("runs", e.Request.PathValue("id"))
	if err != nil || run.GetString("instance") != inst.Id {
		return e.NotFoundError("run not found", nil)
	}
	if s := run.GetString("status"); s != "pending" && s != "running" {
		return e.BadRequestError("run already finished", nil)
	}
	var body runBody
	if err := e.BindBody(&body); err != nil {
		return e.BadRequestError("invalid body", err)
	}
	return body.set(e, run)
}
