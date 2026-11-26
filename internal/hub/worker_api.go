package hub

import (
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

// workerPlans returns the instance's plans with their repository expanded; polling it is the health check.
func workerPlans(e *core.RequestEvent) error {
	inst, err := authInstance(e)
	if err != nil {
		return err
	}
	// raw update so the heartbeat doesn't bump `updated` or fire record hooks
	if _, err := e.App.NonconcurrentDB().Update("instances",
		dbx.Params{"lastHealthCheckAt": types.NowDateTime().String()},
		dbx.HashExp{"id": inst.Id}).Execute(); err != nil {
		return err
	}
	plans, err := e.App.FindRecordsByFilter("plans", "instances.id ?= {:id}", "", 0, 0, dbx.Params{"id": inst.Id})
	if err != nil {
		return err
	}
	if errs := e.App.ExpandRecords(plans, []string{"repository"}, nil); len(errs) > 0 {
		return e.InternalServerError("expand repository", errs)
	}
	// shortcut: workers from before multi-path plans read `path`, and kopia turns "" into their cwd;
	// serve the first path to them until every worker is upgraded, then drop this.
	for _, p := range plans {
		if paths, _ := stringList(p, "paths"); len(paths) > 0 {
			p.WithCustomData(true).Set("path", paths[0])
		}
	}
	return e.JSON(http.StatusOK, plans)
}

// workerCreateRun records a run, only for a plan assigned to the calling instance.
func workerCreateRun(e *core.RequestEvent) error {
	inst, err := authInstance(e)
	if err != nil {
		return err
	}
	var body struct {
		Plan       string `json:"plan"`
		Status     string `json:"status"`
		SnapshotID string `json:"snapshotId"`
		Size       int64  `json:"size"`
		FileCount  int64  `json:"fileCount"`
		Error      string `json:"error"`
		StartedAt  string `json:"startedAt"`
		FinishedAt string `json:"finishedAt"`
	}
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
	run.Set("status", body.Status)
	run.Set("snapshotId", body.SnapshotID)
	run.Set("size", body.Size)
	run.Set("fileCount", body.FileCount)
	run.Set("error", body.Error)
	run.Set("startedAt", body.StartedAt)
	run.Set("finishedAt", body.FinishedAt)
	if err := e.App.Save(run); err != nil {
		return e.BadRequestError("invalid run", err)
	}
	return e.JSON(http.StatusOK, run)
}
