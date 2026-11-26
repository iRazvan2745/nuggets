// Package kopia wraps the kopia CLI for one repository connection.
package kopia

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// maxErrLen keeps errors within what the hub stores; the end of kopia's output has the cause.
const maxErrLen = 4000

// Repo is a kopia repository connection, identified by its own config file
// so one machine can be connected to several repositories at once.
type Repo struct {
	ConfigFile string
}

// Retention is a snapshot retention policy. Zero means "inherit kopia's default", never "keep none".
type Retention struct {
	Latest, Hourly, Daily, Weekly, Monthly, Annual int
}

// Connect connects using a token from `kopia repository status -t -s`. Safe to repeat.
func (r Repo) Connect(ctx context.Context, token string) error {
	// token via stdin: it holds the repo password and argv is visible in ps
	_, err := r.run(ctx, token, "repository", "connect", "from-config", "--token-stdin")
	return err
}

// Policy is what nuggets sets on each snapshotted path. Zero values mean "inherit kopia's default",
// and every field is always sent, so turning an option off in the hub takes effect too.
type Policy struct {
	Retention
	Ignore                                           []string // glob patterns
	Compression                                      string   // a kopia compressor name
	IgnoreFileErrors, IgnoreDirErrors, OneFileSystem bool
}

// SetPolicy sets the snapshot policy for path.
func (r Repo) SetPolicy(ctx context.Context, path string, p Policy) error {
	if path == "" {
		return errors.New("empty path") // kopia would use its working directory
	}
	ret := p.Retention
	args := []string{"policy", "set", path,
		"--compression=" + cmp.Or(p.Compression, "inherit"),
		"--ignore-file-errors=" + trueOrInherit(p.IgnoreFileErrors),
		"--ignore-dir-errors=" + trueOrInherit(p.IgnoreDirErrors),
		"--one-file-system=" + trueOrInherit(p.OneFileSystem),
	}
	for _, k := range []struct {
		name string
		n    int
	}{
		{"latest", ret.Latest}, {"hourly", ret.Hourly}, {"daily", ret.Daily},
		{"weekly", ret.Weekly}, {"monthly", ret.Monthly}, {"annual", ret.Annual},
	} {
		v := "inherit"
		if k.n > 0 {
			v = strconv.Itoa(k.n)
		}
		args = append(args, "--keep-"+k.name+"="+v)
	}
	if _, err := r.run(ctx, "", args...); err != nil {
		return err
	}
	// --clear-ignore also drops any --add-ignore in the same call, so replace the list in two steps.
	if _, err := r.run(ctx, "", "policy", "set", path, "--clear-ignore"); err != nil {
		return err
	}
	if len(p.Ignore) == 0 {
		return nil
	}
	add := []string{"policy", "set", path}
	for _, pattern := range p.Ignore {
		add = append(add, "--add-ignore="+pattern)
	}
	_, err := r.run(ctx, "", add...)
	return err
}

func trueOrInherit(b bool) string {
	if b {
		return "true"
	}
	return "inherit"
}

// Manifest is the part of kopia's snapshot manifest we keep.
type Manifest struct {
	ID    string
	Stats struct {
		TotalSize int64 `json:"totalSize"` // logical source size, not deduplicated storage
		FileCount int64 `json:"fileCount"`
	}
	// kopia 0.23 omits stats from `snapshot create --json`; the root directory summary has the same totals.
	RootEntry struct {
		Summ struct {
			Size  int64 `json:"size"`
			Files int64 `json:"files"`
		} `json:"summ"`
	} `json:"rootEntry"`
}

// Snapshot snapshots path and returns its manifest.
func (r Repo) Snapshot(ctx context.Context, path string) (Manifest, error) {
	var manifest Manifest
	if path == "" {
		return manifest, errors.New("empty path") // kopia would snapshot its working directory
	}
	out, err := r.run(ctx, "", "snapshot", "create", path, "--json")
	if err != nil {
		return manifest, err
	}
	if err := json.NewDecoder(bytes.NewReader(out)).Decode(&manifest); err != nil {
		return manifest, fmt.Errorf("parse snapshot output: %w", err)
	}
	if manifest.Stats.TotalSize == 0 && manifest.Stats.FileCount == 0 {
		manifest.Stats.TotalSize, manifest.Stats.FileCount = manifest.RootEntry.Summ.Size, manifest.RootEntry.Summ.Files
	}
	return manifest, nil
}

func (r Repo) run(ctx context.Context, stdin string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "kopia", append([]string{"--config-file=" + r.ConfigFile}, args...)...)
	cmd.Env = append(os.Environ(), "KOPIA_CHECK_FOR_UPDATES=false")
	// on shutdown let kopia stop cleanly instead of SIGKILL mid-upload
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = time.Minute
	cmd.Stdin = strings.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > maxErrLen {
			msg = "…" + msg[len(msg)-maxErrLen:]
		}
		return out, fmt.Errorf("kopia %s %s: %w: %s", args[0], args[1], err, msg)
	}
	return out, nil
}
