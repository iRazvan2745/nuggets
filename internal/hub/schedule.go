package hub

import (
	"net/http"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/cron"
	"github.com/pocketbase/pocketbase/tools/types"
)

// scheduleSearch is how far fires are looked for either side of now; a yearly schedule still fits.
const scheduleSearch = 366 * 24 * time.Hour

// skewAllowed is how much earlier than a fire a run may start and still count for it: worker clocks drift.
const skewAllowed = 5 * time.Minute

// fires finds a schedule's next fire after now and its last two at or before now, each zero if not
// within scheduleSearch.
// shortcut: workers evaluate schedules in their local time and the hub uses its own; both images are
// UTC, but a worker in another timezone gets fires shifted by the difference. Report workers' zones if that matters.
func fires(s *cron.Schedule, now time.Time) (next, prev, prev2 time.Time) {
	m := now.Truncate(time.Minute)
	for t := m.Add(time.Minute); t.Before(now.Add(scheduleSearch)); t = t.Add(time.Minute) {
		if s.IsDue(cron.NewMoment(t)) {
			next = t
			break
		}
	}
	for t := m; t.After(now.Add(-scheduleSearch)); t = t.Add(-time.Minute) {
		if !s.IsDue(cron.NewMoment(t)) {
			continue
		}
		if prev.IsZero() {
			prev = t
		} else {
			prev2 = t
			break
		}
	}
	return next, prev, prev2
}

// overdue reports whether an instance missed its plan's last two scheduled runs: none started since
// the second-to-last fire. since is its last run's start, or when the plan last changed if later.
func overdue(prev2, since time.Time) bool {
	return !prev2.IsZero() && since.Before(prev2.Add(-skewAllowed))
}

type planSchedule struct {
	Next    string        `json:"next"`    // the next fire; "" when paused or none within a year
	Overdue []overdueInst `json:"overdue"` // online instances that missed the last two scheduled runs
}

type overdueInst struct {
	Instance string `json:"instance"`
	LastRun  string `json:"lastRun"` // "" if it never ran the plan
}

// schedule is each plan's next fire and the online instances that stopped running it, by plan id.
// Offline instances are left out: the dashboard already shows them as offline.
func (r *relay) schedule(e *core.RequestEvent) error {
	out, err := r.planSchedules(e.App, time.Now())
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func (r *relay) planSchedules(app core.App, now time.Time) (map[string]planSchedule, error) {
	plans, err := app.FindAllRecords("plans")
	if err != nil {
		return nil, err
	}
	type activity struct {
		Plan       string `db:"plan"`
		Instance   string `db:"instance"`
		LastStart  string `db:"lastStart"`
		LastFinish string `db:"lastFinish"` // '' sorts below any date, so active runs don't count
		Active     int    `db:"active"`
	}
	var rows []activity
	if err := app.DB().NewQuery(`SELECT plan, instance, MAX(startedAt) AS lastStart, MAX(finishedAt) AS lastFinish,
		SUM(status IN ('pending', 'running')) AS active FROM runs GROUP BY plan, instance`).All(&rows); err != nil {
		return nil, err
	}
	last := map[string]activity{}
	for _, row := range rows {
		last[row.Plan+"/"+row.Instance] = row
	}

	out := map[string]planSchedule{}
	for _, p := range plans {
		ps := planSchedule{Overdue: []overdueInst{}}
		s, err := cron.NewSchedule(p.GetString("schedule"))
		if err != nil || p.GetBool("paused") {
			out[p.Id] = ps
			continue
		}
		next, _, prev2 := fires(s, now)
		if !next.IsZero() {
			dt, _ := types.ParseDateTime(next)
			ps.Next = dt.String()
		}
		for _, inst := range p.GetStringSlice("instances") {
			if !r.connected(inst) {
				continue
			}
			a := last[p.Id+"/"+inst]
			if a.Active > 0 {
				continue // the worker skips fires while a run goes, so a long run isn't missed runs
			}
			// a long run's end counts too, and an edit (unpausing, adding this instance) restarts the count
			since := p.GetDateTime("updated").Time()
			for _, s := range []string{a.LastStart, a.LastFinish} {
				if dt, err := types.ParseDateTime(s); err == nil && dt.Time().After(since) {
					since = dt.Time()
				}
			}
			if overdue(prev2, since) {
				ps.Overdue = append(ps.Overdue, overdueInst{inst, a.LastStart})
			}
		}
		out[p.Id] = ps
	}
	return out, nil
}
