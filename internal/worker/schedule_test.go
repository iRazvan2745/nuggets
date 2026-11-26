package worker

import (
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/tools/cron"
)

func TestDueBetween(t *testing.T) {
	at := func(s string) time.Time {
		// real date: year 0 local time has odd LMT offsets that break minute truncation
		v, err := time.ParseInLocation("2006-01-02 15:04:05", "2026-06-01 "+s, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	daily, _ := cron.NewSchedule("0 3 * * *")
	every, _ := cron.NewSchedule("* * * * *")

	cases := []struct {
		name     string
		s        *cron.Schedule
		from, to string
		want     bool
	}{
		{"ticks within the due minute don't fire", daily, "03:00:10", "03:00:40", false},
		{"tick straddling :00 fires", daily, "02:59:50", "03:00:20", true},
		{"tick exactly on :00 fires", daily, "02:59:30", "03:00:00", true},
		{"window starting on :00 doesn't refire", daily, "03:00:00", "03:00:30", false},
		{"90s gap catches skipped minute", daily, "02:59:10", "03:00:40", true},
		{"far from schedule", daily, "12:00:00", "12:05:00", false},
		{"startup: from == to never fires", every, "03:00:00", "03:00:00", false},
		{"every minute within one minute", every, "03:00:01", "03:00:59", false},
	}
	for _, c := range cases {
		if got := dueBetween(c.s, at(c.from), at(c.to)); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
