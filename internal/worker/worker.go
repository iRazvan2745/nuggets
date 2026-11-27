// Package worker keeps an event stream open to the hub, which pushes this instance's plans and jobs,
// and runs the plans with kopia on schedule.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/pocketbase/tools/cron"

	"pkg.bar/nuggets/internal/kopia"
)

// tickInterval is how often schedules are checked and failed kopia setup is retried.
const tickInterval = 30 * time.Second

// jobTimeout bounds one browse or download job, including sending its result.
const jobTimeout = 30 * time.Minute

// restoreTimeout bounds a restore to disk, which is for what's too big to download.
const restoreTimeout = 24 * time.Hour

// Worker runs one instance's plans: it keeps kopia in sync with the hub and snapshots on schedule.
type Worker struct {
	hub      *Client
	stateDir string
	// AllowCommands lets plans run shell commands on this machine; off unless the operator opts in.
	AllowCommands bool
	// RestoreDir is where restores from the dashboard are written; "" refuses them.
	RestoreDir string

	self    string            // this instance's id, from the hub's hello; kopia snapshots as nuggets@<self>
	plans   []Plan            // last plans pushed; kept while the hub is unreachable
	applied map[string]string // "repo:<id>" / "plan:<id>" -> version last applied to kopia
	repoErr map[string]error  // repo id -> why its last connect failed, for runs to show

	mu       sync.Mutex
	running  map[string]*active // plan id -> its snapshot in flight
	checking map[string]bool    // repo id -> its health check is in flight
	wg       sync.WaitGroup
	roots    sync.Map // snapshot id -> root object id; snapshots never change
}

// New creates a worker keeping kopia configs (and their password files) in stateDir.
func New(hub *Client, stateDir string) (*Worker, error) {
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return nil, err
	}
	return &Worker{hub: hub, stateDir: stateDir, applied: map[string]string{}, repoErr: map[string]error{}, running: map[string]*active{}, checking: map[string]bool{}}, nil
}

// active is a snapshot in flight.
type active struct {
	run  string // the hub's run id, once there is one
	stop context.CancelCauseFunc
}

// errStopped is a run's error when someone stopped it from the dashboard.
var errStopped = errors.New("stopped from nuggets")

type hubEvent struct {
	name string
	data []byte
}

// Run handles the hub's events and schedules until ctx is cancelled, then waits for running work to finish.
// plans, applied and snapshot starts only change on this goroutine.
func (w *Worker) Run(ctx context.Context) {
	events := make(chan hubEvent)
	go w.listen(ctx, events)
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	last := time.Now()
	// catch-up plans also get the fires since the previous process's last tick
	since := w.lastTick()
	for {
		select {
		case <-ctx.Done():
			log.Println("shutting down, waiting for running snapshots")
			w.wg.Wait()
			return
		case ev := <-events:
			w.handle(ctx, ev)
		case <-ticker.C:
			w.reconcile(ctx) // retries what failed; a no-op otherwise
			t := time.Now()
			w.startDue(ctx, last, t, since)
			last = t
			if w.plans != nil { // until the hub's first plans arrive, keep since for them
				since = time.Time{}
				w.saveTick(t)
			}
		}
	}
}

// listen keeps the hub's event stream open, reconnecting with backoff, and passes its events on.
func (w *Worker) listen(ctx context.Context, events chan<- hubEvent) {
	backoff := time.Second
	fresh := true // until the hub has heard from this process once
	for ctx.Err() == nil {
		start := time.Now()
		err := w.hub.Events(ctx, fresh, func(name string, data []byte) {
			fresh = false
			select {
			case events <- hubEvent{name, data}:
			case <-ctx.Done():
			}
		})
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > time.Minute {
			backoff = time.Second // the stream was up; this is a fresh outage
		}
		log.Printf("hub event stream: %v; reconnecting in %v", err, backoff)
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
		}
		backoff = min(backoff*2, time.Minute)
	}
}

// handle applies one hub event.
func (w *Worker) handle(ctx context.Context, ev hubEvent) {
	switch ev.name {
	case "plans":
		var plans []Plan
		if err := json.Unmarshal(ev.data, &plans); err != nil {
			log.Println("plans from hub:", err)
			return
		}
		w.plans = plans
		if w.self == "" {
			log.Println("the hub sent no hello, so it's older than this worker; upgrade it: nothing connects until then")
		}
		w.reconcile(ctx)
	case "hello": // sent before plans
		var msg struct{ Instance string }
		json.Unmarshal(ev.data, &msg)
		w.self = msg.Instance
	case "health": // daily from the hub, or "run now" on the repository's page
		var msg struct {
			Repository         string
			VerifyFilesPercent float64
		}
		json.Unmarshal(ev.data, &msg)
		w.health(ctx, msg.Repository, msg.VerifyFilesPercent)
	case "snapshot": // "snapshot now" from the dashboard
		var msg struct{ Plan, Run string }
		json.Unmarshal(ev.data, &msg)
		for _, p := range w.plans {
			if p.ID == msg.Plan {
				w.snapshot(ctx, p, msg.Run)
				return
			}
		}
		log.Printf("snapshot now: plan %s isn't assigned here", msg.Plan)
		if msg.Run != "" { // or the hub's pending run would wait forever
			w.wg.Add(1)
			go func() {
				defer w.wg.Done()
				w.finish(ctx, Plan{Name: msg.Plan}, msg.Run, Run{Plan: msg.Plan, Status: "failed", Error: "the plan isn't assigned to this instance any more", StartedAt: now(), FinishedAt: now()})
			}()
		}
	case "stop": // from the run's page
		var msg struct{ Run string }
		json.Unmarshal(ev.data, &msg)
		w.mu.Lock()
		for _, a := range w.running {
			if a.run == msg.Run {
				a.stop(errStopped) // kopia gets SIGINT; the run then finishes as failed
				w.mu.Unlock()
				return
			}
		}
		w.mu.Unlock()
		// not running here: its end never reached the hub, or it ended just now (then the hub refuses this)
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			w.finish(ctx, Plan{Name: "run " + msg.Run}, msg.Run, Run{Status: "failed", Error: errStopped.Error() + "; it wasn't running on this instance", StartedAt: now(), FinishedAt: now()})
		}()
	case "job":
		var j Job
		if err := json.Unmarshal(ev.data, &j); err != nil {
			log.Println("job from hub:", err)
			return
		}
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			w.job(ctx, j)
		}()
	}
}

// Job is a request from the hub: read one of a snapshot's directories or files, or check or initialize a repository.
type Job struct {
	ID string `json:"id"`
	// "list" (a directory, as kopia's JSON), "file", "zip" (a directory), or "check" / "init" a repository
	Kind       string `json:"kind"`
	Token      string `json:"token"` // check and init: the repository's connect token
	Repository string `json:"repository"`
	Snapshot   string `json:"snapshot"`
	Path       string `json:"path"` // inside the snapshot, no leading slash; "" is its root
}

// job runs a job into a temp file and sends it to the hub; on failure the hub gets the error instead.
func (w *Worker) job(ctx context.Context, j Job) {
	timeout := jobTimeout
	if j.Kind == "restore" {
		timeout = restoreTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// shortcut: the whole result lands on disk first, so its length is known and a broken upload
	// can't pass as a complete download; stream it if worker disk space becomes the limit
	dir, err := os.MkdirTemp(w.stateDir, "job-")
	if err != nil {
		w.replyError(ctx, j, err)
		return
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "out.zip")
	contentType, err := w.runJob(ctx, j, out)
	if err != nil {
		w.replyError(ctx, j, err)
		return
	}
	f, err := os.Open(out)
	if err != nil {
		w.replyError(ctx, j, err)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		w.replyError(ctx, j, err)
		return
	}
	if err := w.hub.Reply(ctx, j.ID, f, st.Size(), contentType); err != nil {
		log.Printf("job %s %s: reply: %v", j.Kind, j.Path, err)
	}
}

func (w *Worker) replyError(ctx context.Context, j Job, err error) {
	log.Printf("job %s %s: %v", j.Kind, j.Path, err)
	if err := w.hub.ReplyError(ctx, j.ID, err); err != nil {
		log.Printf("job %s %s: reply: %v", j.Kind, j.Path, err)
	}
}

// runJob writes the job's result to out and returns its content type.
func (w *Worker) runJob(ctx context.Context, j Job, out string) (string, error) {
	if j.Kind == "check" || j.Kind == "init" {
		// a throwaway config next to out, so the plans' connection to this repository is left alone
		scratch := kopia.Repo{ConfigFile: filepath.Join(filepath.Dir(out), "check.config")}
		if j.Kind == "init" {
			if err := scratch.Create(ctx, j.Token); err != nil {
				return "", err
			}
		}
		ok, err := scratch.Check(ctx, j.Token)
		if err != nil {
			return "", err
		}
		b, _ := json.Marshal(map[string]bool{"initialized": ok})
		return "application/json", os.WriteFile(out, b, 0o600)
	}
	repo := w.repo(j.Repository)
	inside := func(base string) string {
		if j.Path == "" {
			return base
		}
		return base + "/" + j.Path
	}
	if j.Kind == "restore" {
		if w.RestoreDir == "" {
			return "", errors.New("this instance doesn't restore to disk; set RESTORE_DIR on its worker to a writable folder")
		}
		base := path.Base("/" + j.Path)
		if j.Path == "" {
			base = j.Snapshot
		}
		// a new folder each time, so a restore never overwrites anything
		dir, err := os.MkdirTemp(w.RestoreDir, time.Now().Format("20060102-150405")+"-")
		if err != nil {
			return "", err
		}
		target := filepath.Join(dir, base)
		if err := repo.Restore(ctx, inside(j.Snapshot), target); err != nil {
			return "", fmt.Errorf("restoring to %s: %w", target, err)
		}
		b, _ := json.Marshal(map[string]string{"target": target})
		return "application/json", os.WriteFile(out, b, 0o600)
	}
	if j.Kind == "zip" {
		return "application/zip", repo.RestoreZip(ctx, inside(j.Snapshot), out)
	}
	if j.Kind != "list" && j.Kind != "file" {
		return "", errors.New("unknown job kind " + j.Kind)
	}
	root, ok := w.roots.Load(j.Snapshot)
	if !ok {
		r, err := repo.RootObject(ctx, j.Snapshot)
		if err != nil {
			return "", err
		}
		root, _ = w.roots.LoadOrStore(j.Snapshot, r)
	}
	f, err := os.Create(out)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := repo.Show(ctx, inside(root.(string)), f); err != nil {
		return "", err
	}
	if j.Kind == "list" {
		return "application/json", nil
	}
	return "application/octet-stream", f.Close()
}

func (w *Worker) repo(id string) kopia.Repo {
	return kopia.Repo{ConfigFile: filepath.Join(w.stateDir, id+".config")}
}

// reconcile connects changed repos and sets policies of changed plans; failures retry on the next tick.
func (w *Worker) reconcile(ctx context.Context) {
	if w.self == "" {
		return // without our name, snapshots would land under the machine's hostname
	}
	for _, p := range w.plans {
		r := p.Expand.Repository
		if w.applied["repo:"+r.ID] != r.Updated {
			// connect resets user@host until set-client: a snapshot starting in between would land under
			// the OS hostname, so wait for this repository's runs to end (the next tick retries)
			if w.repoBusy(r.ID) {
				continue
			}
			if err := w.repo(r.ID).Connect(ctx, r.ConnectToken); err != nil {
				log.Printf("repo %s: %v", r.Name, err)
				w.repoErr[r.ID] = err
				continue
			}
			// before any policy or snapshot: both are keyed by user@host, which connect just reset
			if err := w.repo(r.ID).SetClient(ctx, "nuggets", w.self); err != nil {
				log.Printf("repo %s: %v", r.Name, err)
				w.repoErr[r.ID] = err
				continue
			}
			w.applied["repo:"+r.ID] = r.Updated
			delete(w.repoErr, r.ID)
			log.Printf("repo %s: connected", r.Name)
		}

		version := policyVersion(p)
		if w.applied["plan:"+p.ID] == version {
			continue
		}
		policy := kopia.Policy{
			Retention: kopia.Retention{
				Latest: p.KeepLatest, Hourly: p.KeepHourly, Daily: p.KeepDaily,
				Weekly: p.KeepWeekly, Monthly: p.KeepMonthly, Annual: p.KeepAnnual,
			},
			Ignore: p.Ignore, Compression: p.Compression,
			IgnoreFileErrors: p.IgnoreFileErrors, IgnoreDirErrors: p.IgnoreDirErrors, OneFileSystem: p.OneFileSystem,
		}
		ok := true
		for _, path := range p.Paths {
			if err := w.repo(r.ID).SetPolicy(ctx, path, policy); err != nil {
				log.Printf("plan %s: %s: %v", p.Name, path, err)
				ok = false
			}
		}
		if !ok {
			continue
		}
		w.applied["plan:"+p.ID] = version
		log.Printf("plan %s: policy set", p.Name)
	}
}

// policyVersion identifies a plan's policy as applied; policies live in the repo,
// so a repo change needs them set again too.
func policyVersion(p Plan) string {
	return p.Updated + "|" + p.Expand.Repository.Updated
}

// startDue starts the plans whose schedule fired in (from, to]; catch-up plans from since instead, if earlier.
func (w *Worker) startDue(ctx context.Context, from, to, since time.Time) {
	for _, p := range w.plans {
		if p.Paused {
			continue
		}
		s, err := cron.NewSchedule(p.Schedule)
		if err != nil {
			log.Printf("plan %s: %v", p.Name, err)
			continue
		}
		start := from
		if p.CatchUp && !since.IsZero() && since.Before(from) {
			start = since
		}
		if dueBetween(s, start, to) {
			w.snapshot(ctx, p, "")
		}
	}
}

// snapshot runs the plan in the background unless it's already running. The hub sees the run as it
// goes: created at the start (or, for snapshot now, the hub's pending run runID taken over), updated
// as each step starts and ends, then finished. If the hub can't be reached at the start, the run is
// reported once, at the end.
func (w *Worker) snapshot(ctx context.Context, p Plan, runID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.running[p.ID] != nil {
		log.Printf("plan %s: still running, skipping", p.Name)
		if runID != "" { // or the hub's pending run would wait forever
			w.wg.Add(1)
			go func() {
				defer w.wg.Done()
				w.finish(ctx, p, runID, Run{Plan: p.ID, Status: "failed", Error: "the plan was already running on this instance", StartedAt: now(), FinishedAt: now()})
			}()
		}
		return
	}
	runCtx, stop := context.WithCancelCause(ctx)
	a := &active{run: runID, stop: stop}
	w.running[p.ID] = a
	w.wg.Add(1)
	// read here, not in the goroutine: reconcile writes `applied` on this goroutine
	policySet := w.applied["plan:"+p.ID] == policyVersion(p)
	notReady := "kopia policy not set yet; see the worker log"
	if err := w.repoErr[p.Expand.Repository.ID]; err != nil {
		notReady = "can't connect to the repository: " + err.Error()
		if kopia.NotInitialized(err) {
			notReady = "the repository isn't initialized yet; initialize it on its page in nuggets"
		}
	}

	go func() {
		defer w.wg.Done()
		defer func() {
			w.mu.Lock()
			delete(w.running, p.ID)
			w.mu.Unlock()
			stop(nil)
		}()

		log.Printf("plan %s: snapshot %s", p.Name, strings.Join(p.Paths, " "))
		run := Run{Plan: p.ID, Status: "running", StartedAt: now()}
		id := runID
		var err error
		// background context: these must reach the hub even during shutdown; do() bounds each call
		if id == "" {
			id, err = w.hub.ReportRun(context.Background(), run)
		} else {
			err = w.hub.UpdateRun(context.Background(), id, run)
		}
		if err != nil {
			log.Printf("plan %s: report start: %v", p.Name, err)
		}
		w.mu.Lock()
		a.run = id // a scheduled run only now has one
		w.mu.Unlock()
		progress := func() {
			if id == "" {
				return
			}
			if err := w.hub.UpdateRun(context.Background(), id, run); err != nil {
				log.Printf("plan %s: report progress: %v", p.Name, err)
			}
		}

		if policySet {
			execute(runCtx, p, w.AllowCommands, &run, w.repo(p.Expand.Repository.ID).Snapshot, runCommand, progress)
			// the steps keep what each one hit; the run's error says why
			if errors.Is(context.Cause(runCtx), errStopped) {
				run.Status, run.Error = "failed", errStopped.Error()
			}
		} else {
			// a half-applied policy may have lost its ignore rules, so snapshotting could back up excluded files
			run.Status, run.Error = "failed", notReady
		}
		run.FinishedAt = now()
		log.Printf("plan %s: %s %s%s", p.Name, run.Status, run.SnapshotID, run.Error)
		w.finish(ctx, p, id, run)
	}()
}

// finishRetries × finishRetryDelay is how long a finished run keeps trying to reach a hub that's
// down, e.g. restarting; without it the run would show as running until this worker restarts.
var finishRetries, finishRetryDelay = 24, 5 * time.Second

// finish reports a finished run: as an update of the hub's record when there is one, else as a new run.
func (w *Worker) finish(ctx context.Context, p Plan, id string, run Run) {
	for attempt := 0; ; attempt++ {
		// fresh context: the run must still be reported if we're shutting down
		c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		var err error
		if id != "" {
			err = w.hub.UpdateRun(c, id, run)
		} else {
			_, err = w.hub.ReportRun(c, run)
		}
		cancel()
		if err == nil {
			return
		}
		// a hub that answered won't change its mind; retries also stop at shutdown, to stop quickly
		var refused *HubError
		if errors.As(err, &refused) && refused.Status < 500 || attempt >= finishRetries || ctx.Err() != nil {
			// shortcut: given up on, a created run stays "running" until this worker restarts; add a
			// local queue if hub outages outlast the retries
			log.Printf("plan %s: report run: %v", p.Name, err)
			return
		}
		select {
		case <-time.After(finishRetryDelay):
		case <-ctx.Done():
		}
	}
}

// repoBusy reports whether a plan using the repository is snapshotting.
func (w *Worker) repoBusy(repo string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range w.plans {
		if p.Expand.Repository.ID == repo && w.running[p.ID] != nil {
			return true
		}
	}
	return false
}
