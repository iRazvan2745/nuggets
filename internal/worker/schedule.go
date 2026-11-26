package worker

import (
	"time"

	"github.com/pocketbase/pocketbase/tools/cron"
)

// dueBetween reports whether s fires on any minute start in (from, to], in the worker's local time.
// The first check passes from=now, so runs missed while the worker was down are not backfilled.
func dueBetween(s *cron.Schedule, from, to time.Time) bool {
	if from.Before(to.Add(-24 * time.Hour)) {
		from = to.Add(-24 * time.Hour) // after a long sleep, catch up at most one day of minutes
	}
	for m := from.Truncate(time.Minute).Add(time.Minute); !m.After(to); m = m.Add(time.Minute) {
		if s.IsDue(cron.NewMoment(m)) {
			return true
		}
	}
	return false
}
