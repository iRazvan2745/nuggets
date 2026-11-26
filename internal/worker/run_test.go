package worker

import (
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"pkg.bar/nuggets/internal/kopia"
)

func TestExecute(t *testing.T) {
	snap := func(_ context.Context, path string, _ func(string)) (kopia.Manifest, error) {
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
			execute(context.Background(), tc.plan, tc.allow, &run, snap, command, nil)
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
	long := func(_ context.Context, path string, _ func(string)) (kopia.Manifest, error) {
		return kopia.Manifest{}, errors.New(strings.Repeat("x", 15000))
	}
	var run Run
	execute(context.Background(), Plan{Paths: []string{"/a", "/b"}}, false, &run, long, nil, nil)
	if len(run.Error) > maxRunErrLen {
		t.Errorf("error is %d bytes, over the hub's %d", len(run.Error), maxRunErrLen)
	}
}

func TestExecuteRunsAfterCommandOnShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // shutdown arrived mid-run
	snap := func(ctx context.Context, _ string, _ func(string)) (kopia.Manifest, error) {
		return kopia.Manifest{}, ctx.Err()
	}
	var after error = errors.New("not run")
	command := func(ctx context.Context, _ string) error { after = ctx.Err(); return after }
	var run Run
	execute(ctx, Plan{Paths: []string{"/a"}, AfterCommand: "post"}, true, &run, snap, command, nil)
	if after != nil {
		t.Errorf("after command saw %v, want a live context", after)
	}
}

func TestRunCommandTimeoutStopsPipeline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	// sleep holds the output pipe; if only sh were signalled, this would wait out WaitDelay (30s)
	if err := runCommand(ctx, "sleep 37.123 | cat"); err == nil {
		t.Fatal("expected timeout error")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %v: pipeline children outlived the timeout", d)
	}
	if out, _ := exec.Command("pgrep", "-f", "sleep 37.123").Output(); len(out) > 0 {
		t.Fatalf("pipeline child still running: pid %s", out)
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

func TestExecuteSteps(t *testing.T) {
	snap := func(_ context.Context, path string, _ func(string)) (kopia.Manifest, error) {
		var m kopia.Manifest
		if path == "/bad" {
			return m, errors.New("boom")
		}
		m.ID, m.Stats.TotalSize = "id"+path, 10
		return m, nil
	}
	failing := func(fail string) func(context.Context, string) error {
		return func(_ context.Context, c string) error {
			if c == fail {
				return errors.New("exit 1")
			}
			return nil
		}
	}
	// summary: kind:name:snapshotId:error per step
	steps := func(r Run) string {
		var out []string
		for _, s := range r.Steps {
			if s.StartedAt == "" || s.FinishedAt < s.StartedAt {
				t.Errorf("step %s has bad times %q..%q", s.Name, s.StartedAt, s.FinishedAt)
			}
			out = append(out, s.Kind+":"+s.Name+":"+s.SnapshotID+":"+s.Error)
		}
		return strings.Join(out, " ")
	}

	var run Run
	execute(context.Background(), Plan{Paths: []string{"/a", "/bad"}, BeforeCommand: "pre", AfterCommand: "post"}, true, &run, snap, failing(""), nil)
	if got, want := steps(run), "before:pre:: path:/a:id/a: path:/bad::boom after:post::"; got != want {
		t.Errorf("steps\n got %s\nwant %s", got, want)
	}
	if run.Steps[1].Size != 10 {
		t.Errorf("path step size %d, want 10", run.Steps[1].Size)
	}

	run = Run{}
	execute(context.Background(), Plan{Paths: []string{"/a"}, BeforeCommand: "pre", AfterCommand: "post"}, true, &run, snap, failing("pre"), nil)
	if got, want := steps(run), "before:pre::exit 1 after:post::"; got != want {
		t.Errorf("before fails: steps\n got %s\nwant %s", got, want)
	}

	run = Run{}
	execute(context.Background(), Plan{Paths: []string{"/a"}, BeforeCommand: "pre"}, false, &run, snap, nil, nil)
	if len(run.Steps) != 0 {
		t.Errorf("refused run has steps %v, want none", run.Steps)
	}
}

func TestExecuteReportsProgress(t *testing.T) {
	changed := int64(7)
	snap := func(context.Context, string, func(string)) (kopia.Manifest, error) {
		return kopia.Manifest{ID: "x", ChangedFiles: &changed}, nil
	}
	var run Run
	var seen []string
	execute(context.Background(), Plan{Paths: []string{"/a"}}, false, &run, snap, nil, func() {
		s := run.Steps[len(run.Steps)-1]
		seen = append(seen, s.Name+" finished="+strconv.FormatBool(s.FinishedAt != ""))
	})
	if got, want := strings.Join(seen, ", "), "/a finished=false, /a finished=true"; got != want {
		t.Errorf("progress saw %q, want %q: once as the step starts, once as it ends", got, want)
	}
	if c := run.Steps[0].ChangedFiles; c == nil || *c != 7 {
		t.Errorf("step changed files %v, want 7", c)
	}
}
