// Package worker polls the hub for this instance's plans and runs them with kopia.
package worker

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/pocketbase/tools/cron"
	"github.com/pocketbase/pocketbase/tools/types"

	"pkg.bar/nuggets/internal/kopia"
)

const pollInterval = 30 * time.Second

// Worker runs one instance's plans: it keeps kopia in sync with the hub and snapshots on schedule.
type Worker struct {
	hub      *Client
	stateDir string
	// AllowCommands lets plans run shell commands on this machine; off unless the operator opts in.
	AllowCommands bool

	plans   []Plan            // last plans fetched; kept while the hub is unreachable
	applied map[string]string // "repo:<id>" / "plan:<id>" -> version last applied to kopia

	mu      sync.Mutex
	running map[string]bool // plan ids with a snapshot in flight
	wg      sync.WaitGroup
}

// New creates a worker keeping kopia configs (and their password files) in stateDir.
func New(hub *Client, stateDir string) (*Worker, error) {
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return nil, err
	}
	return &Worker{hub: hub, stateDir: stateDir, applied: map[string]string{}, running: map[string]bool{}}, nil
}

// Run polls and schedules until ctx is cancelled, then waits for running snapshots to finish.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	last := time.Now()
	for {
		if err := w.poll(ctx); err != nil {
			log.Println("poll:", err)
		}
		now := time.Now()
		w.startDue(ctx, last, now)
		last = now

		select {
		case <-ctx.Done():
			log.Println("shutting down, waiting for running snapshots")
			w.wg.Wait()
			return
		case <-ticker.C:
		}
	}
}

func (w *Worker) poll(ctx context.Context) error {
	plans, err := w.hub.Plans(ctx)
	if err != nil {
		return err
	}
	w.plans = plans
	w.reconcile(ctx)
	return nil
}

func (w *Worker) repo(id string) kopia.Repo {
	return kopia.Repo{ConfigFile: filepath.Join(w.stateDir, id+".config")}
}

// reconcile connects changed repos and sets policies of changed plans; failures retry on the next poll.
func (w *Worker) reconcile(ctx context.Context) {
	for _, p := range w.plans {
		r := p.Expand.Repository
		if w.applied["repo:"+r.ID] != r.Updated {
			if err := w.repo(r.ID).Connect(ctx, r.ConnectToken); err != nil {
				log.Printf("repo %s: %v", r.Name, err)
				continue
			}
			w.applied["repo:"+r.ID] = r.Updated
			log.Printf("repo %s: connected", r.Name)
		}

		// policies live in the repo, so a repo change needs them set again too
		version := p.Updated + "|" + r.Updated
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

func (w *Worker) startDue(ctx context.Context, from, to time.Time) {
	for _, p := range w.plans {
		s, err := cron.NewSchedule(p.Schedule)
		if err != nil {
			log.Printf("plan %s: %v", p.Name, err)
			continue
		}
		if dueBetween(s, from, to) {
			w.snapshot(ctx, p)
		}
	}
}

// snapshot runs the plan in the background unless it's already running, then reports the run to the hub.
func (w *Worker) snapshot(ctx context.Context, p Plan) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.running[p.ID] {
		log.Printf("plan %s: still running, skipping", p.Name)
		return
	}
	w.running[p.ID] = true
	w.wg.Add(1)

	go func() {
		defer w.wg.Done()
		defer func() {
			w.mu.Lock()
			delete(w.running, p.ID)
			w.mu.Unlock()
		}()

		log.Printf("plan %s: snapshot %s", p.Name, strings.Join(p.Paths, " "))
		run := Run{Plan: p.ID, StartedAt: time.Now().UTC().Format(types.DefaultDateLayout)}
		execute(ctx, p, w.AllowCommands, &run, w.repo(p.Expand.Repository.ID).Snapshot, runCommand)
		run.FinishedAt = time.Now().UTC().Format(types.DefaultDateLayout)
		log.Printf("plan %s: %s %s%s", p.Name, run.Status, run.SnapshotID, run.Error)

		// fresh context: the run must still be reported if we're shutting down
		postCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		// shortcut: a run that can't be posted (hub down) is only logged; add a local queue if that matters
		if err := w.hub.ReportRun(postCtx, run); err != nil {
			log.Printf("plan %s: report run: %v", p.Name, err)
		}
	}()
}
