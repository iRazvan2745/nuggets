package worker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"pkg.bar/nuggets/internal/version"
)

// Repository is a kopia repository as served by the hub.
type Repository struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	ConnectToken string `json:"connectToken"`
	Updated      string `json:"updated"`
}

// Plan is a backup plan assigned to this instance, with its repository expanded.
type Plan struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Paths    []string `json:"paths"`
	Schedule string   `json:"schedule"`
	Paused   bool     `json:"paused"`  // the schedule doesn't fire; snapshot now still runs it
	CatchUp  bool     `json:"catchUp"` // run once after a restart if the schedule fired while the worker was down
	// kopia policy options, set on every path
	Ignore           []string `json:"ignore"`
	Compression      string   `json:"compression"`
	IgnoreFileErrors bool     `json:"ignoreFileErrors"`
	IgnoreDirErrors  bool     `json:"ignoreDirErrors"`
	OneFileSystem    bool     `json:"oneFileSystem"`
	// shell commands run once around each run, only when the worker allows commands
	BeforeCommand string `json:"beforeCommand"`
	AfterCommand  string `json:"afterCommand"`
	Updated       string `json:"updated"`
	KeepLatest    int    `json:"keepLatest"`
	KeepHourly    int    `json:"keepHourly"`
	KeepDaily     int    `json:"keepDaily"`
	KeepWeekly    int    `json:"keepWeekly"`
	KeepMonthly   int    `json:"keepMonthly"`
	KeepAnnual    int    `json:"keepAnnual"`
	Expand        struct {
		Repository Repository `json:"repository"`
	} `json:"expand"`
}

// Run is the outcome of one snapshot, reported to the hub.
type Run struct {
	Plan       string `json:"plan"`
	Status     string `json:"status"` // "success" or "failed"
	SnapshotID string `json:"snapshotId,omitempty"`
	Size       int64  `json:"size,omitempty"`
	FileCount  int64  `json:"fileCount,omitempty"`
	Error      string `json:"error,omitempty"`
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt"`
	Steps      []Step `json:"steps,omitempty"`
}

// Step is one timed stage of a run: the before command, one path's snapshot, or the after command.
type Step struct {
	Kind         string `json:"kind"` // "before", "path" or "after"
	Name         string `json:"name"` // the command or the path
	StartedAt    string `json:"startedAt"`
	FinishedAt   string `json:"finishedAt"`
	Error        string `json:"error,omitempty"`
	SnapshotID   string `json:"snapshotId,omitempty"`
	Size         int64  `json:"size,omitempty"`
	FileCount    int64  `json:"fileCount,omitempty"`
	ChangedFiles *int64 `json:"changedFiles,omitempty"` // new or modified files; absent when unknown
	Progress     string `json:"progress,omitempty"`     // kopia's latest progress line while a path snapshots
}

// Client talks to the hub's /api/worker routes as one instance.
type Client struct {
	BaseURL string
	Token   string
}

// streamIdle is how long the event stream may stay silent; the hub pings every 30s, so longer
// means a dead connection the OS hasn't noticed yet.
var streamIdle = 90 * time.Second

// Events reads the hub's event stream, calling fn for each event, until the stream ends or ctx is done.
// The hub sends this instance's plans first; keeping the stream open is the health check.
// fresh tells the hub this worker just started, so runs it had in flight are lost.
func (c *Client) Events(ctx context.Context, fresh bool, fn func(name string, data []byte)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	path := "/api/worker/events"
	if fresh {
		path += "?fresh=1"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set(version.Header, version.Version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return hubError(req, resp)
	}
	idle := time.AfterFunc(streamIdle, cancel)
	defer idle.Stop()
	return readEvents(resp.Body, func(name string, data []byte) {
		// paused while fn runs: a worker busy connecting to a slow repository is not a silent hub
		idle.Stop()
		fn(name, data)
		idle.Reset(streamIdle)
	})
}

// readEvents parses a server-sent event stream; it only returns on error, since the stream never ends cleanly.
func readEvents(r io.Reader, fn func(name string, data []byte)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 64<<20) // plans carry repository connect tokens of up to 20 KB each
	var name string
	var data []byte
	for sc.Scan() {
		line := sc.Bytes()
		switch {
		case len(line) == 0:
			if name != "" || data != nil {
				fn(name, data)
			}
			name, data = "", nil
		case line[0] == ':': // comment
		default:
			k, v, _ := bytes.Cut(line, []byte(":"))
			v = bytes.TrimPrefix(v, []byte(" "))
			switch string(k) {
			case "event":
				name = string(v)
			case "data":
				if data != nil {
					data = append(data, '\n')
				}
				data = append(data, v...) // copies: the scanner reuses line
			}
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}

// Reply answers a hub job with size bytes of body.
func (c *Client) Reply(ctx context.Context, id string, body io.Reader, size int64, contentType string) error {
	return c.reply(ctx, id, body, size, contentType, false)
}

// ReplyError answers a hub job with a failure the hub shows to whoever asked.
func (c *Client) ReplyError(ctx context.Context, id string, jobErr error) error {
	msg := jobErr.Error()
	return c.reply(ctx, id, strings.NewReader(msg), int64(len(msg)), "text/plain", true)
}

// reply POSTs a job's answer; not through do, whose timeout would cut long downloads.
func (c *Client) reply(ctx context.Context, id string, body io.Reader, size int64, contentType string, failed bool) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/worker/jobs/"+url.PathEscape(id), body)
	if err != nil {
		return err
	}
	req.ContentLength = size // the hub forwards it, so a cut-short download fails instead of saving truncated
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", contentType)
	if failed {
		req.Header.Set("X-Nuggets-Error", "1")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return hubError(req, resp)
	}
	return nil
}

// HubError is a response from the hub that wasn't a success.
type HubError struct {
	Status int
	msg    string
}

func (e *HubError) Error() string { return e.msg }

// hubError reads a PocketBase error response.
func hubError(req *http.Request, resp *http.Response) error {
	var e struct {
		Message string
		Data    any
	}
	json.NewDecoder(resp.Body).Decode(&e)
	return &HubError{resp.StatusCode, fmt.Sprintf("%s %s: %d %s %v", req.Method, req.URL.Path, resp.StatusCode, e.Message, e.Data)}
}

// ReportRun records a run, finished or just started, and returns its id.
func (c *Client) ReportRun(ctx context.Context, r Run) (string, error) {
	var created struct{ ID string }
	err := c.do(ctx, http.MethodPost, "/api/worker/runs", r, &created)
	return created.ID, err
}

// UpdateRun moves an unfinished run along: started, a step done, finished.
func (c *Client) UpdateRun(ctx context.Context, id string, r Run) error {
	return c.do(ctx, http.MethodPatch, "/api/worker/runs/"+url.PathEscape(id), r, nil)
}

// Health is what a health check of a repository found: maintenance, verify and storage size.
type Health struct {
	Error            string `json:"error"`            // each failed step's error, one per line; "" if all went well
	MaintenanceOwner string `json:"maintenanceOwner"` // user@host that runs maintenance, as it is after the check
	StoredSize       int64  `json:"storedSize"`       // bytes in storage; 0 if unknown
}

// ReportHealth sends a repository health check's results.
func (c *Client) ReportHealth(ctx context.Context, repository string, h Health) error {
	return c.do(ctx, http.MethodPost, "/api/worker/repositories/"+url.PathEscape(repository)+"/health", h, nil)
}

// requestTimeout bounds every hub call so a hung hub can't stall scheduling.
var requestTimeout = 15 * time.Second

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	var body bytes.Buffer
	if in != nil {
		if err := json.NewEncoder(&body).Encode(in); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return hubError(req, resp)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
