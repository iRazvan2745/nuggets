package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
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
}

// Client talks to the hub's /api/worker routes as one instance.
type Client struct {
	BaseURL string
	Token   string
}

// Plans fetches this instance's plans; the hub also records it as a health check.
func (c *Client) Plans(ctx context.Context) ([]Plan, error) {
	var plans []Plan
	return plans, c.do(ctx, http.MethodGet, "/api/worker/plans", nil, &plans)
}

// ReportRun records a finished run.
func (c *Client) ReportRun(ctx context.Context, r Run) error {
	return c.do(ctx, http.MethodPost, "/api/worker/runs", r, nil)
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
		var e struct {
			Message string
			Data    any
		}
		json.NewDecoder(resp.Body).Decode(&e)
		return fmt.Errorf("%s %s: %d %s %v", method, path, resp.StatusCode, e.Message, e.Data)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
