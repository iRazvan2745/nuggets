package hub

import (
	"errors"
	"mime"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

// snapshotNow starts a plan on each of its connected instances, as if its schedule had come due.
func (r *relay) snapshotNow(e *core.RequestEvent) error {
	plan, err := e.App.FindRecordById("plans", e.Request.PathValue("id"))
	if err != nil {
		return e.NotFoundError("plan not found", nil)
	}
	instances, err := e.App.FindRecordsByIds("instances", plan.GetStringSlice("instances"))
	if err != nil {
		return err
	}
	runs, err := e.App.FindCollectionByNameOrId("runs")
	if err != nil {
		return err
	}
	started, offline, busy := []string{}, []string{}, []string{}
	for _, inst := range instances {
		name := inst.GetString("name")
		// one at a time per plan and instance, as the worker runs them
		if active, _ := e.App.FindFirstRecordByFilter("runs", "plan = {:p} && instance = {:i} && (status = 'pending' || status = 'running')",
			dbx.Params{"p": plan.Id, "i": inst.Id}); active != nil {
			busy = append(busy, name)
			continue
		}
		if !r.connected(inst.Id) {
			offline = append(offline, name)
			continue
		}
		// pending until the worker picks it up; its startedAt is when it was asked for
		run := core.NewRecord(runs)
		run.Set("plan", plan.Id)
		run.Set("instance", inst.Id)
		run.Set("status", "pending")
		run.Set("startedAt", types.NowDateTime())
		if err := e.App.Save(run); err != nil {
			return err
		}
		if r.send(inst.Id, event{"snapshot", map[string]string{"plan": plan.Id, "run": run.Id}}) {
			started = append(started, name)
		} else {
			// it dropped off just now; its next connect would resend the run, but don't promise that
			if err := e.App.Delete(run); err != nil {
				return err
			}
			offline = append(offline, name)
		}
	}
	return e.JSON(http.StatusOK, map[string][]string{"started": started, "offline": offline, "busy": busy})
}

// stopRun stops a pending or running run. Its worker stops it and reports it failed; with the
// instance offline nothing would ever report it, so the hub fails it itself (which also clears a
// run stuck as running after its worker gave up reporting it).
func (r *relay) stopRun(e *core.RequestEvent) error {
	run, err := e.App.FindRecordById("runs", e.Request.PathValue("id"))
	if err != nil {
		return e.NotFoundError("run not found", nil)
	}
	status := run.GetString("status")
	if status != "pending" && status != "running" {
		return e.BadRequestError("the run already finished", nil)
	}
	if r.send(run.GetString("instance"), event{"stop", map[string]string{"run": run.Id}}) {
		return e.NoContent(http.StatusAccepted)
	}
	run.Set("status", "failed")
	run.Set("error", map[string]string{
		"pending": "stopped from nuggets before it started",
		"running": "stopped from nuggets while its instance was offline",
	}[status])
	run.Set("finishedAt", types.NowDateTime())
	if err := e.App.Save(run); err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

var hexID = regexp.MustCompile(`^[0-9a-f]{16,64}$`)

// snapshotRequest checks a browser's ?snapshot=&path= against the run; both end up as kopia arguments.
func snapshotRequest(e *core.RequestEvent) (run *core.Record, repository, snapshot, rel string, err error) {
	run, err = e.App.FindRecordById("runs", e.Request.PathValue("id"))
	if err != nil {
		return nil, "", "", "", e.NotFoundError("run not found", nil)
	}
	q := e.Request.URL.Query()
	snapshot = q.Get("snapshot")
	// only this run's own snapshots, and only ids: anything else could reach kopia as a flag or another object
	if !hexID.MatchString(snapshot) || !slices.Contains(strings.Fields(run.GetString("snapshotId")), snapshot) {
		return nil, "", "", "", e.BadRequestError("not a snapshot of this run", nil)
	}
	rel = strings.Trim(q.Get("path"), "/")
	if rel != "" {
		for _, seg := range strings.Split(rel, "/") {
			if seg == "" || seg == "." || seg == ".." || strings.ContainsRune(seg, 0) {
				return nil, "", "", "", e.BadRequestError("invalid path", nil)
			}
		}
	}
	plan, err := e.App.FindRecordById("plans", run.GetString("plan"))
	if err != nil {
		return nil, "", "", "", e.NotFoundError("plan not found", nil)
	}
	return run, plan.GetString("repository"), snapshot, rel, nil
}

// askErr turns a relay failure into a response the page can show.
func askErr(e *core.RequestEvent, err error) error {
	if errors.Is(err, errOffline) {
		return e.Error(http.StatusServiceUnavailable, "the instance that made this run is offline", nil)
	}
	return e.Error(http.StatusGatewayTimeout, err.Error(), nil)
}

// files lists a directory inside one of a run's snapshots, read by the instance that made the run.
func (r *relay) files(e *core.RequestEvent) error {
	run, repo, snapshot, rel, err := snapshotRequest(e)
	if err != nil {
		return err
	}
	reply, finish, err := r.ask(e, run.GetString("instance"),
		map[string]any{"kind": "list", "repository": repo, "snapshot": snapshot, "path": rel}, time.Minute)
	if err != nil {
		return askErr(e, err)
	}
	defer finish()
	return pipe(e, reply, nil)
}

// download sends a file, or a folder as a zip, from one of a run's snapshots.
// Links can't carry an Authorization header, so it also takes a superuser file token in ?token=.
func (r *relay) download(e *core.RequestEvent) error {
	if e.Auth == nil {
		if rec, err := e.App.FindAuthRecordByToken(e.Request.URL.Query().Get("token"), core.TokenTypeFile); err == nil {
			e.Auth = rec
		}
	}
	if e.Auth == nil || !e.Auth.IsSuperuser() {
		return e.UnauthorizedError("superusers only", nil)
	}
	run, repo, snapshot, rel, err := snapshotRequest(e)
	if err != nil {
		return err
	}
	kind, name := "file", path.Base("/"+rel)
	if e.Request.URL.Query().Get("type") == "dir" {
		kind = "zip"
		if rel == "" {
			name = snapshot
		}
		name += ".zip"
	}
	// shortcut: the worker restores the whole download to its disk before sending it, so a big folder
	// waits up to this long with nothing to show; stream it if that hurts
	reply, finish, err := r.ask(e, run.GetString("instance"),
		map[string]any{"kind": kind, "repository": repo, "snapshot": snapshot, "path": rel}, 30*time.Minute)
	if err != nil {
		return askErr(e, err)
	}
	defer finish()
	return pipe(e, reply, map[string]string{
		"Content-Disposition": mime.FormatMediaType("attachment", map[string]string{"filename": name}),
	})
}

// repositoryJob has a worker check ("check") or create ("init") a repository and pipes back
// {"initialized": bool}. Only workers whose plans use the repository get its credentials; a repository
// no plan uses yet goes to any connected worker, since someone has to check it before plans exist.
func (r *relay) repositoryJob(kind string, timeout time.Duration) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		repo, err := e.App.FindRecordById("repositories", e.Request.PathValue("id"))
		if err != nil {
			return e.NotFoundError("repository not found", nil)
		}
		plans, err := e.App.FindRecordsByFilter("plans", "repository = {:r}", "", 0, 0, dbx.Params{"r": repo.Id})
		if err != nil {
			return err
		}
		var candidates []string
		for _, p := range plans {
			candidates = append(candidates, p.GetStringSlice("instances")...)
		}
		if len(candidates) == 0 {
			candidates = r.connectedIDs()
		}
		for _, inst := range candidates {
			if !r.connected(inst) {
				continue
			}
			reply, finish, err := r.ask(e, inst, map[string]any{"kind": kind, "repository": repo.Id, "token": repo.GetString("connectToken")}, timeout)
			if errors.Is(err, errOffline) {
				continue // dropped off just now
			}
			if err != nil {
				return askErr(e, err)
			}
			defer finish()
			return pipe(e, reply, nil)
		}
		return e.Error(http.StatusServiceUnavailable, "no instance is online to reach the storage", nil)
	}
}

// restoreTimeout matches the worker's: restores to disk are for what's too big to download.
const restoreTimeout = 24 * time.Hour

// restore has the instance that made the run write a file or folder from one of its snapshots to its
// RESTORE_DIR, and returns {"target": path} on that machine.
// shortcut: the browser request waits for the whole restore; if it gives up (closed tab, proxy timeout)
// the restore still finishes on the worker, only the reply is lost. Report progress like runs if that hurts.
func (r *relay) restore(e *core.RequestEvent) error {
	run, repo, snapshot, rel, err := snapshotRequest(e)
	if err != nil {
		return err
	}
	reply, finish, err := r.ask(e, run.GetString("instance"),
		map[string]any{"kind": "restore", "repository": repo, "snapshot": snapshot, "path": rel}, restoreTimeout)
	if err != nil {
		return askErr(e, err)
	}
	defer finish()
	return pipe(e, reply, nil)
}
