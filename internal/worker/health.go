package worker

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"pkg.bar/nuggets/internal/kopia"
)

// healthTimeout bounds one repository health check; full maintenance and verify scale with the repository.
const healthTimeout = 12 * time.Hour

// health checks one of this worker's repositories in the background and reports what it found to the hub.
func (w *Worker) health(ctx context.Context, repo string, verifyPercent float64) {
	// read here, not in the goroutine: reconcile writes these on this goroutine
	connected := w.applied["repo:"+repo] != ""
	connErr := w.repoErr[repo]
	me := "nuggets@" + w.self
	w.mu.Lock()
	if w.checking[repo] {
		w.mu.Unlock()
		log.Printf("repo %s: health check already running, skipping", repo)
		return
	}
	w.checking[repo] = true
	w.mu.Unlock()
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		defer func() {
			w.mu.Lock()
			delete(w.checking, repo)
			w.mu.Unlock()
		}()
		var h Health
		if connected {
			ctx, cancel := context.WithTimeout(ctx, healthTimeout)
			h = checkHealth(ctx, w.repo(repo), me, verifyPercent)
			cancel()
		} else {
			h.Error = "this instance isn't connected to the repository"
			if connErr != nil {
				h.Error += ": " + connErr.Error()
			}
		}
		log.Printf("repo %s: health checked; %s", repo, h.Error)
		// background context: the result must reach the hub even during shutdown; do() bounds the call
		if err := w.hub.ReportHealth(context.Background(), repo, h); err != nil {
			log.Printf("repo %s: report health: %v", repo, err)
		}
	}()
}

// checkHealth runs maintenance (when it's ours to run), verifies snapshots and measures storage.
func checkHealth(ctx context.Context, r kopia.Repo, me string, verifyPercent float64) Health {
	var h Health
	var errs []string
	m, err := r.MaintenanceInfo(ctx)
	switch {
	case err != nil:
		errs = append(errs, "maintenance: "+err.Error())
	case !claimMaintenance(m, me, time.Now()):
		h.MaintenanceOwner = m.Owner // another client runs it, on schedule
	default:
		if err := r.Maintain(ctx); err != nil {
			errs = append(errs, "maintenance: "+err.Error())
		}
		if m, err := r.MaintenanceInfo(ctx); err == nil {
			h.MaintenanceOwner = m.Owner
		}
	}
	if err := r.Verify(ctx, verifyPercent); err != nil {
		errs = append(errs, "verify: "+err.Error())
	}
	if n, err := r.StoredSize(ctx); err != nil {
		errs = append(errs, "storage size: "+err.Error())
	} else {
		h.StoredSize = n
	}
	h.Error = strings.Join(errs, "\n")
	if len(h.Error) > maxRunErrLen {
		h.Error = h.Error[:maxRunErrLen-len("…")] + "…"
	}
	return h
}

// claimMaintenance reports whether this worker should take over and run the repository's maintenance.
// Another client keeping it on schedule (say KopiaUI) is left alone; an owner that stopped running it,
// like the random container hostname workers had before they snapshotted as nuggets@<instance>, is replaced.
func claimMaintenance(m kopia.Maintenance, me string, now time.Time) bool {
	return m.Owner == "" || m.Owner == me || strings.HasPrefix(m.Owner, "nuggets@") ||
		m.Schedule.NextFullMaintenance.Before(now.Add(-24*time.Hour))
}

// lastTick is when the previous worker process last checked schedules; zero if unknown.
func (w *Worker) lastTick() time.Time {
	b, err := os.ReadFile(filepath.Join(w.stateDir, "last-tick"))
	if err != nil {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339, strings.TrimSpace(string(b)))
	return t
}

func (w *Worker) saveTick(t time.Time) {
	if err := os.WriteFile(filepath.Join(w.stateDir, "last-tick"), []byte(t.Format(time.RFC3339)), 0o600); err != nil {
		log.Println("save last tick:", err)
	}
}
