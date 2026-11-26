package worker

import (
	"context"
	"errors"
	"strings"
	"testing"

	"pkg.bar/nuggets/internal/kopia"
)

func TestExecute(t *testing.T) {
	snap := func(_ context.Context, path string) (kopia.Manifest, error) {
		var m kopia.Manifest
		if path == "/bad" {
			return m, errors.New("boom")
		}
		m.ID = "id" + path
		m.Stats.TotalSize, m.Stats.FileCount = 10, 2
		return m, nil
	}
	for _, tc := range []struct {
		name          string
		plan          Plan
		allow         bool
		failCommand   string
		status        string
		ids           string
		size          int64
		errHas        string
		wantCommands  string
		wantSnapshots bool
	}{
		{name: "paths summed", plan: Plan{Paths: []string{"/a", "/b"}}, status: "success", ids: "id/a id/b", size: 20},
		{name: "one path fails, others kept", plan: Plan{Paths: []string{"/a", "/bad", "/b"}}, status: "failed", ids: "id/a id/b", size: 20, errHas: "/bad: boom"},
		{name: "no paths", plan: Plan{}, status: "failed", errHas: "no paths"},
		{name: "commands not allowed", plan: Plan{Paths: []string{"/a"}, BeforeCommand: "x"}, status: "failed", errHas: "ALLOW_COMMANDS"},
		{name: "commands wrap snapshots", plan: Plan{Paths: []string{"/a"}, BeforeCommand: "pre", AfterCommand: "post"}, allow: true, status: "success", ids: "id/a", size: 10, wantCommands: "pre,post"},
		{name: "before fails skips snapshots, after still runs", plan: Plan{Paths: []string{"/a"}, BeforeCommand: "pre", AfterCommand: "post"}, allow: true, failCommand: "pre", status: "failed", errHas: "before command", wantCommands: "pre,post"},
		{name: "after fails fails run", plan: Plan{Paths: []string{"/a"}, AfterCommand: "post"}, allow: true, failCommand: "post", status: "failed", ids: "id/a", size: 10, errHas: "after command", wantCommands: "post"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ran []string
			command := func(_ context.Context, c string) error {
				ran = append(ran, c)
				if c == tc.failCommand {
					return errors.New("exit 1")
				}
				return nil
			}
			var run Run
			execute(context.Background(), tc.plan, tc.allow, &run, snap, command)
			if run.Status != tc.status || run.SnapshotID != tc.ids || run.Size != tc.size {
				t.Errorf("got status=%q ids=%q size=%d, want %q %q %d", run.Status, run.SnapshotID, run.Size, tc.status, tc.ids, tc.size)
			}
			if !strings.Contains(run.Error, tc.errHas) || (tc.errHas == "") != (run.Error == "") {
				t.Errorf("error %q, want it to contain %q", run.Error, tc.errHas)
			}
			if got := strings.Join(ran, ","); got != tc.wantCommands {
				t.Errorf("commands ran %q, want %q", got, tc.wantCommands)
			}
		})
	}
}

func TestExecuteCapsError(t *testing.T) {
	long := func(_ context.Context, path string) (kopia.Manifest, error) {
		return kopia.Manifest{}, errors.New(strings.Repeat("x", 15000))
	}
	var run Run
	execute(context.Background(), Plan{Paths: []string{"/a", "/b"}}, false, &run, long, nil)
	if len(run.Error) > maxRunErrLen {
		t.Errorf("error is %d bytes, over the hub's %d", len(run.Error), maxRunErrLen)
	}
}

func TestRunCommand(t *testing.T) {
	if err := runCommand(context.Background(), "true"); err != nil {
		t.Errorf("true: %v", err)
	}
	if err := runCommand(context.Background(), "echo oops >&2; exit 3"); err == nil || !strings.Contains(err.Error(), "oops") {
		t.Errorf("failing command: got %v, want error with its output", err)
	}
}
