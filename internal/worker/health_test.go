package worker

import (
	"context"
	"strings"
	"testing"
	"time"

	"pkg.bar/nuggets/internal/kopia"
)

func TestClaimMaintenance(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	info := func(owner string, nextFull time.Time) kopia.Maintenance {
		var m kopia.Maintenance
		m.Owner, m.Schedule.NextFullMaintenance = owner, nextFull
		return m
	}
	for _, tc := range []struct {
		name string
		m    kopia.Maintenance
		want bool
	}{
		{"unowned", info("", time.Time{}), true},
		{"ours", info("nuggets@i1", now.Add(time.Hour)), true},
		{"another instance", info("nuggets@i2", now.Add(time.Hour)), true},
		{"another client on schedule", info("me@laptop", now.Add(-time.Hour)), false},
		{"old container hostname, stopped", info("root@3f2a9c1d", now.Add(-48*time.Hour)), true},
	} {
		if got := claimMaintenance(tc.m, "nuggets@i1", now); got != tc.want {
			t.Errorf("%s: claim %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestCatchUpAfterRestart(t *testing.T) {
	client, calls, _ := fakeHub(t)
	w, err := New(client, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// the previous process last ticked at 02:59; this one starts at 09:00, after the 03:00 run
	w.saveTick(time.Date(2026, 11, 27, 2, 59, 0, 0, time.Local))
	since := w.lastTick()
	from, to := time.Date(2026, 11, 27, 9, 0, 0, 0, time.Local), time.Date(2026, 11, 27, 9, 0, 30, 0, time.Local)

	w.plans = []Plan{{ID: "p1", Name: "missed", Schedule: "0 3 * * *"}}
	w.startDue(context.Background(), from, to, since)
	w.wg.Wait()
	if len(calls()) != 0 {
		t.Fatalf("hub calls %q, want none: the plan doesn't catch up", calls())
	}

	w.plans[0].CatchUp = true
	w.startDue(context.Background(), from, to, since)
	w.wg.Wait()
	if got := strings.Join(calls(), ", "); !strings.HasPrefix(got, "POST /api/worker/runs running") {
		t.Errorf("hub calls %q, want the missed run started", got)
	}
}
