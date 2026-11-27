package hub

import (
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/pocketbase/pocketbase/tools/cron"
	"github.com/pocketbase/pocketbase/tools/types"

	_ "pkg.bar/nuggets/migrations"
)

func TestFires(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	weekdays, _ := cron.NewSchedule("0 3 * * 1-5")
	// Monday 2026-11-30 10:00: last fires were Monday 03:00 and the Friday before
	next, prev, prev2 := fires(weekdays, at("2026-11-30 10:00"))
	if !next.Equal(at("2026-12-01 03:00")) || !prev.Equal(at("2026-11-30 03:00")) || !prev2.Equal(at("2026-11-27 03:00")) {
		t.Errorf("fires %v, %v, %v", next, prev, prev2)
	}

	if overdue(prev2, at("2026-11-27 03:00")) {
		t.Error("ran on Friday, missed only Monday: not overdue yet")
	}
	if overdue(prev2, at("2026-11-27 02:58")) {
		t.Error("started a little before the fire (clock skew): counts")
	}
	if !overdue(prev2, at("2026-11-26 03:00")) {
		t.Error("missed Friday and Monday: overdue")
	}
	if overdue(time.Time{}, time.Time{}) {
		t.Error("a schedule that never fired can't be overdue")
	}
}

func testApp(t *testing.T) *tests.TestApp {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	if err := app.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	return app
}

func save(t *testing.T, app core.App, collection string, fields map[string]any) *core.Record {
	c, err := app.FindCollectionByNameOrId(collection)
	if err != nil {
		t.Fatal(err)
	}
	rec := core.NewRecord(c)
	rec.Load(fields)
	if err := app.Save(rec); err != nil {
		t.Fatal(collection, err)
	}
	return rec
}

func TestFailStuckRuns(t *testing.T) {
	app := testApp(t)
	online := save(t, app, "instances", map[string]any{"name": "online"})
	offline := save(t, app, "instances", map[string]any{"name": "offline"})
	repo := save(t, app, "repositories", map[string]any{"name": "r", "connectToken": "x"})
	plan := save(t, app, "plans", map[string]any{"name": "p", "repository": repo.Id, "paths": []string{"/a"},
		"schedule": "0 3 * * *", "instances": []string{online.Id, offline.Id}})
	run := func(inst string, quiet time.Duration) *core.Record {
		rec := save(t, app, "runs", map[string]any{"plan": plan.Id, "instance": inst, "status": "running", "startedAt": types.NowDateTime()})
		if _, err := app.DB().Update("runs", dbx.Params{"updated": types.NowDateTime().Add(-quiet).String()}, dbx.HashExp{"id": rec.Id}).Execute(); err != nil {
			t.Fatal(err)
		}
		return rec
	}
	stuck, busy, away := run(online.Id, time.Hour), run(online.Id, time.Minute), run(offline.Id, time.Hour)

	r := newRelay()
	r.conns[online.Id] = &conn{}
	r.failStuckRuns(app)

	for _, tc := range []struct {
		name string
		run  *core.Record
		want string
	}{{"silent on a connected instance", stuck, "failed"}, {"recently updated", busy, "running"}, {"instance offline", away, "running"}} {
		got, err := app.FindRecordById("runs", tc.run.Id)
		if err != nil {
			t.Fatal(err)
		}
		if got.GetString("status") != tc.want {
			t.Errorf("%s: status %q, want %q", tc.name, got.GetString("status"), tc.want)
		}
	}
}

func TestPlanSchedulesOverdue(t *testing.T) {
	app := testApp(t)
	inst := save(t, app, "instances", map[string]any{"name": "i"})
	repo := save(t, app, "repositories", map[string]any{"name": "r", "connectToken": "x"})
	ago := func(d time.Duration) string { return types.NowDateTime().Add(-d).String() }
	plan := func(name string) *core.Record {
		p := save(t, app, "plans", map[string]any{"name": name, "repository": repo.Id, "paths": []string{"/a"},
			"schedule": "0 * * * *", "instances": []string{inst.Id}})
		if _, err := app.DB().Update("plans", dbx.Params{"updated": ago(5 * time.Hour)}, dbx.HashExp{"id": p.Id}).Execute(); err != nil {
			t.Fatal(err)
		}
		return p
	}
	run := func(p *core.Record, status, started, finished string) {
		save(t, app, "runs", map[string]any{"plan": p.Id, "instance": inst.Id, "status": status, "startedAt": started, "finishedAt": finished})
	}
	never := plan("never ran")
	running := plan("long run going")
	run(running, "running", ago(3*time.Hour), "")
	finished := plan("long run just ended")
	run(finished, "success", ago(3*time.Hour), ago(10*time.Minute))
	stopped := plan("stopped running")
	run(stopped, "success", ago(3*time.Hour), ago(170*time.Minute))

	r := newRelay()
	r.conns[inst.Id] = &conn{}
	out, err := r.planSchedules(app, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		plan *core.Record
		want int
	}{{never, 1}, {running, 0}, {finished, 0}, {stopped, 1}} {
		if got := out[tc.plan.Id]; len(got.Overdue) != tc.want || got.Next == "" {
			t.Errorf("%s: %+v, want %d overdue and a next run", tc.plan.GetString("name"), got, tc.want)
		}
	}
}
