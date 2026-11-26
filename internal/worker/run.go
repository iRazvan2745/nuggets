package worker

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/pocketbase/pocketbase/tools/types"

	"pkg.bar/nuggets/internal/kopia"
)

// commandTimeout bounds before/after commands, matching kopia's default action timeout.
const commandTimeout = 5 * time.Minute

// maxRunErrLen is the hub's limit on runs.error; a longer report would be rejected.
const maxRunErrLen = 20000

// execute runs one plan: the before command, a snapshot of every path, then the after command.
// It fills the run's outcome and one step per stage; one failed path fails the run but the other paths still go.
// progress, if set, is called as each step starts and ends, with run showing the steps so far.
func execute(ctx context.Context, p Plan, allowCommands bool, run *Run,
	snapshot func(context.Context, string, func(string)) (kopia.Manifest, error),
	command func(context.Context, string) error,
	progress func(),
) {
	if progress == nil {
		progress = func() {}
	}
	var errs, ids []string
	// step times a stage and records it, unfinished while it runs; a failed stage's error also fails the run
	step := func(kind, name string, f func(*Step) error) error {
		run.Steps = append(run.Steps, Step{Kind: kind, Name: name, StartedAt: now()})
		progress()
		s := run.Steps[len(run.Steps)-1]
		err := f(&s)
		s.FinishedAt = now()
		if err != nil {
			s.Error = err.Error()
		}
		run.Steps[len(run.Steps)-1] = s
		progress()
		return err
	}
	switch {
	case (p.BeforeCommand != "" || p.AfterCommand != "") && !allowCommands:
		errs = append(errs, "plan has before/after commands, but this worker doesn't run commands (set ALLOW_COMMANDS=true)")
	case len(p.Paths) == 0:
		errs = append(errs, "plan has no paths")
	default:
		before := true
		if p.BeforeCommand != "" {
			if err := step("before", p.BeforeCommand, func(*Step) error { return command(ctx, p.BeforeCommand) }); err != nil {
				errs, before = append(errs, "before command: "+err.Error()), false
			}
		}
		for _, path := range p.Paths {
			if !before {
				break
			}
			err := step("path", path, func(s *Step) error {
				// shown while the step runs; the finished step (s) carries none
				m, err := snapshot(ctx, path, func(line string) {
					run.Steps[len(run.Steps)-1].Progress = line
					progress()
				})
				if err != nil {
					return err
				}
				s.SnapshotID, s.Size, s.FileCount, s.ChangedFiles = m.ID, m.Stats.TotalSize, m.Stats.FileCount, m.ChangedFiles
				return nil
			})
			if err != nil {
				errs = append(errs, path+": "+err.Error())
				continue
			}
			s := run.Steps[len(run.Steps)-1]
			ids = append(ids, s.SnapshotID)
			run.Size += s.Size
			run.FileCount += s.FileCount
		}
		// like `finally`: cleanup such as unlocking a database runs even when the snapshot failed,
		// and on shutdown too (exec won't start under a cancelled ctx); its own timeout still applies
		if p.AfterCommand != "" {
			if err := step("after", p.AfterCommand, func(*Step) error { return command(context.WithoutCancel(ctx), p.AfterCommand) }); err != nil {
				errs = append(errs, "after command: "+err.Error())
			}
		}
	}

	run.SnapshotID = strings.Join(ids, " ")
	run.Status = "success"
	if len(errs) > 0 {
		run.Status, run.Error = "failed", strings.Join(errs, "\n")
		if len(run.Error) > maxRunErrLen {
			run.Error = run.Error[:maxRunErrLen-len("…")] + "…"
		}
	}
}

// runCommand runs a plan's shell command with a timeout, returning the end of its output on failure.
func runCommand(ctx context.Context, command string) error {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	// own process group, so a timeout stops the whole pipeline (pg_dump | gzip), not just sh
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGINT) }
	cmd.WaitDelay = 30 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 2000 {
			msg = "…" + msg[len(msg)-2000:]
		}
		return fmt.Errorf("%w: %s", err, msg)
	}
	return nil
}

// now is a timestamp in PocketBase's date format.
func now() string { return time.Now().UTC().Format(types.DefaultDateLayout) }
