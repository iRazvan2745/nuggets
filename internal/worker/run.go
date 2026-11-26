package worker

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"pkg.bar/nuggets/internal/kopia"
)

// commandTimeout bounds before/after commands, matching kopia's default action timeout.
const commandTimeout = 5 * time.Minute

// maxRunErrLen is the hub's limit on runs.error; a longer report would be rejected.
const maxRunErrLen = 20000

// execute runs one plan: the before command, a snapshot of every path, then the after command.
// It fills the run's outcome; one failed path fails the run but the other paths still go.
func execute(ctx context.Context, p Plan, allowCommands bool, run *Run,
	snapshot func(context.Context, string) (kopia.Manifest, error),
	command func(context.Context, string) error,
) {
	var errs, ids []string
	switch {
	case (p.BeforeCommand != "" || p.AfterCommand != "") && !allowCommands:
		errs = append(errs, "plan has before/after commands, but this worker doesn't run commands (set ALLOW_COMMANDS=true)")
	case len(p.Paths) == 0:
		errs = append(errs, "plan has no paths")
	default:
		before := true
		if p.BeforeCommand != "" {
			if err := command(ctx, p.BeforeCommand); err != nil {
				errs, before = append(errs, "before command: "+err.Error()), false
			}
		}
		for _, path := range p.Paths {
			if !before {
				break
			}
			m, err := snapshot(ctx, path)
			if err != nil {
				errs = append(errs, path+": "+err.Error())
				continue
			}
			ids = append(ids, m.ID)
			run.Size += m.Stats.TotalSize
			run.FileCount += m.Stats.FileCount
		}
		// like `finally`: cleanup such as unlocking a database runs even when the snapshot failed
		if p.AfterCommand != "" {
			if err := command(ctx, p.AfterCommand); err != nil {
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
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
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
