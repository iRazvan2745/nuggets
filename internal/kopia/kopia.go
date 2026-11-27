// Package kopia wraps the kopia CLI for one repository connection.
package kopia

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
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

// Connect connects using a token from `kopia repository status -t -s` (or one the hub's form built). Safe to repeat.
func (r Repo) Connect(ctx context.Context, token string) error {
	// token via stdin: it holds the repo password and argv is visible in ps
	_, err := r.run(ctx, token, "repository", "connect", "from-config", "--token-stdin")
	return err
}

// NotInitialized reports whether err is kopia finding no repository in the storage.
func NotInitialized(err error) bool {
	return err != nil && strings.Contains(err.Error(), "repository not initialized")
}

// Check connects to see whether the token's storage holds a repository, then disconnects; r should be
// a throwaway config. An error means it couldn't tell: unreachable, bad credentials, wrong password…
func (r Repo) Check(ctx context.Context, token string) (initialized bool, err error) {
	if err := r.Connect(ctx, token); err != nil {
		if NotInitialized(err) {
			return false, nil
		}
		return false, err
	}
	_, err = r.run(ctx, "", "repository", "disconnect") // also drops the cache connect made
	return true, err
}

// Create creates a repository in the token's storage, encrypted with the token's password, without
// connecting r. kopia refuses storage that already holds anything, so it can't overwrite a repository.
func (r Repo) Create(ctx context.Context, token string) error {
	_, err := r.run(ctx, token, "repository", "create", "from-config", "--token-stdin", "--create-only")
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
	// some kopia versions omit stats from `snapshot create --json`; the root directory summary has the totals.
	RootEntry struct {
		Summ struct {
			Size  int64 `json:"size"`
			Files int64 `json:"files"`
		} `json:"summ"`
	} `json:"rootEntry"`
	// ChangedFiles counts files kopia had to read because they were new or modified (deletions aren't
	// counted); nil if the stored manifest couldn't be read after the snapshot.
	ChangedFiles *int64 `json:"-"`
}

// Snapshot snapshots path and returns its manifest. progress, if set, gets kopia's progress line
// every couple of seconds, like "0 hashing, 1808 hashed (343.2 MB), … (85.0%) 2s left".
func (r Repo) Snapshot(ctx context.Context, path string, progress func(string)) (Manifest, error) {
	var manifest Manifest
	if path == "" {
		return manifest, errors.New("empty path") // kopia would snapshot its working directory
	}
	args := []string{"snapshot", "create", path, "--json"}
	if progress != nil {
		// off by default without a terminal
		args = append(args, "--progress", "--progress-update-interval=2s")
	}
	var out bytes.Buffer
	if err := r.runTo(ctx, "", &out, progress, args...); err != nil {
		return manifest, err
	}
	if err := json.NewDecoder(&out).Decode(&manifest); err != nil {
		return manifest, fmt.Errorf("parse snapshot output: %w", err)
	}
	// totals from the root directory summary: where kopia does include stats, their fileCount
	// counts only the files it had to read, not all of them
	if s := manifest.RootEntry.Summ; s.Size != 0 || s.Files != 0 {
		manifest.Stats.TotalSize, manifest.Stats.FileCount = s.Size, s.Files
	}
	// the stored manifest has the change stats `create --json` leaves out; the snapshot already
	// succeeded, so failing to read them only leaves ChangedFiles unknown
	if stored, err := r.storedManifest(ctx, manifest.ID); err == nil {
		manifest.ChangedFiles = &stored.Stats.NonCachedFiles
	}
	return manifest, nil
}

// storedManifest is the part of a snapshot's stored manifest (`kopia manifest show`) we read.
type storedManifest struct {
	RootEntry struct {
		Obj string `json:"obj"`
	} `json:"rootEntry"`
	Stats struct {
		NonCachedFiles int64 `json:"nonCachedFiles"`
	} `json:"stats"`
}

func (r Repo) storedManifest(ctx context.Context, snapshotID string) (storedManifest, error) {
	var m storedManifest
	out, err := r.run(ctx, "", "manifest", "show", snapshotID)
	if err != nil {
		return m, err
	}
	// the JSON follows "// key: value" header lines
	var body []byte
	for _, line := range bytes.SplitAfter(out, []byte("\n")) {
		if !bytes.HasPrefix(line, []byte("//")) {
			body = append(body, line...)
		}
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return m, fmt.Errorf("snapshot %s: parse manifest: %w", snapshotID, err)
	}
	return m, nil
}

func (r Repo) run(ctx context.Context, stdin string, args ...string) ([]byte, error) {
	var out bytes.Buffer
	err := r.runTo(ctx, stdin, &out, nil, args...)
	return out.Bytes(), err
}

// runTo runs kopia with its output streamed to stdout, and its progress lines, if any, to progress.
func (r Repo) runTo(ctx context.Context, stdin string, stdout io.Writer, progress func(string), args ...string) error {
	cmd := exec.CommandContext(ctx, "kopia", append([]string{"--config-file=" + r.ConfigFile}, args...)...)
	cmd.Env = append(os.Environ(), "KOPIA_CHECK_FOR_UPDATES=false")
	// on shutdown let kopia stop cleanly instead of SIGKILL mid-upload
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = time.Minute
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Stdout = stdout
	stderr := &stderrWriter{progress: progress}
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		stderr.Write([]byte{'\n'}) // the last line may be unterminated
		msg := strings.TrimSpace(maintenanceNote.ReplaceAllString(stderr.rest.String(), ""))
		if len(msg) > maxErrLen {
			msg = "…" + msg[len(msg)-maxErrLen:]
		}
		return fmt.Errorf("kopia %s %s: %w: %s", args[0], args[1], err, msg)
	}
	return nil
}

// progressLine is kopia's progress line after its spinner character; kopia redraws it with \r.
var progressLine = regexp.MustCompile(`^[|/\-\\*] (\d+ hashing, .*)`)

// maintenanceNote is what kopia prints the first time it uses a repository; errors read better without it.
var maintenanceNote = regexp.MustCompile(`(?s)NOTE: Kopia will perform quick maintenance.*?for more information\.`)

// stderrWriter hands kopia's progress lines to progress and keeps the rest for error messages.
type stderrWriter struct {
	progress func(string)
	line     []byte
	rest     bytes.Buffer
}

func (w *stderrWriter) Write(p []byte) (int, error) {
	for _, b := range p {
		if b != '\r' && b != '\n' {
			w.line = append(w.line, b)
			continue
		}
		if m := progressLine.FindSubmatch(bytes.TrimSpace(w.line)); m != nil {
			if w.progress != nil {
				w.progress(string(m[1]))
			}
		} else if len(bytes.TrimSpace(w.line)) > 0 {
			w.rest.Write(w.line)
			w.rest.WriteByte('\n')
		}
		w.line = w.line[:0]
	}
	return len(p), nil
}

// RootObject is the object id of a snapshot's root directory, which `show` needs (it won't take a snapshot id).
func (r Repo) RootObject(ctx context.Context, snapshotID string) (string, error) {
	m, err := r.storedManifest(ctx, snapshotID)
	if err != nil {
		return "", err
	}
	if m.RootEntry.Obj == "" {
		return "", fmt.Errorf("snapshot %s: no root directory in its manifest", snapshotID)
	}
	return m.RootEntry.Obj, nil
}

// Show writes the contents of an object path (root object id, optionally /sub/path) to w:
// a file's bytes, or a directory's listing as kopia's JSON.
func (r Repo) Show(ctx context.Context, objectPath string, w io.Writer) error {
	return r.runTo(ctx, "", w, nil, "show", objectPath)
}

// RestoreZip writes a snapshot directory (snapshot id, optionally /sub/path) to target as a zip; target must not exist.
func (r Repo) RestoreZip(ctx context.Context, source, target string) error {
	_, err := r.run(ctx, "", "restore", source, target, "--mode=zip")
	return err
}

// SetClient sets the user@host this connection snapshots as. kopia names snapshot sources (and their
// policies and retention) after it, defaulting to the OS user and hostname, which a recreated
// container changes. Connect resets it, so call it after every Connect.
func (r Repo) SetClient(ctx context.Context, username, hostname string) error {
	_, err := r.run(ctx, "", "repository", "set-client", "--username="+username, "--hostname="+hostname)
	return err
}

// Maintenance is who runs the repository's maintenance and when its next full maintenance is due.
type Maintenance struct {
	Owner    string // user@host; "" if nobody claimed it yet (the first snapshot does)
	Schedule struct {
		NextFullMaintenance time.Time `json:"nextFullMaintenance"`
	} `json:"schedule"`
}

// MaintenanceInfo reads the repository's maintenance owner and schedule.
func (r Repo) MaintenanceInfo(ctx context.Context) (Maintenance, error) {
	var m Maintenance
	out, err := r.run(ctx, "", "maintenance", "info", "--json")
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(out, &m); err != nil {
		return m, fmt.Errorf("parse maintenance info: %w", err)
	}
	return m, nil
}

// Maintain makes this connection the maintenance owner and runs full maintenance, which is what
// deletes the data of snapshots that retention expired.
func (r Repo) Maintain(ctx context.Context) error {
	if _, err := r.run(ctx, "", "maintenance", "set", "--owner=me"); err != nil {
		return err
	}
	_, err := r.run(ctx, "", "maintenance", "run", "--full")
	return err
}

// Verify checks that every snapshot's data is in storage, and downloads and checks percent% of the files.
func (r Repo) Verify(ctx context.Context, percent float64) error {
	_, err := r.run(ctx, "", "snapshot", "verify", "--verify-files-percent="+strconv.FormatFloat(percent, 'f', -1, 64))
	return err
}

// StoredSize is the bytes the repository takes in storage: deduplicated, compressed, encrypted.
func (r Repo) StoredSize(ctx context.Context) (int64, error) {
	out, err := r.run(ctx, "", "blob", "stats", "--raw")
	if err != nil {
		return 0, err
	}
	m := blobTotal.FindSubmatch(out)
	if m == nil {
		return 0, fmt.Errorf("blob stats: no total in %q", out)
	}
	return strconv.ParseInt(string(m[1]), 10, 64)
}

var blobTotal = regexp.MustCompile(`(?m)^Total: (\d+)$`)

// Restore writes a snapshot's directory or file (snapshot id, optionally /sub/path) to target, whose
// parent must exist.
func (r Repo) Restore(ctx context.Context, source, target string) error {
	_, err := r.run(ctx, "", "restore", source, target)
	return err
}
