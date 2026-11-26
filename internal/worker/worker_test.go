package worker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeHub records the run reports it gets; POSTs get the id "r1".
func fakeHub(t *testing.T) (*Client, func() []string, func() Run) {
	var mu sync.Mutex
	var calls []string
	var last Run
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var run Run
		json.NewDecoder(r.Body).Decode(&run)
		mu.Lock()
		calls = append(calls, r.Method+" "+r.URL.Path+" "+run.Status)
		last = run
		mu.Unlock()
		if r.Method == http.MethodPost {
			w.Write([]byte(`{"id":"r1"}`))
		}
	}))
	t.Cleanup(hub.Close)
	get := func() []string { mu.Lock(); defer mu.Unlock(); return calls }
	return &Client{BaseURL: hub.URL, Token: "x"}, get, func() Run { mu.Lock(); defer mu.Unlock(); return last }
}

func TestSnapshotRefusesWithoutPolicy(t *testing.T) {
	client, calls, last := fakeHub(t)
	w, err := New(client, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// reconcile never succeeded for this plan, so `applied` has no entry for it
	w.snapshot(context.Background(), Plan{ID: "p1", Name: "p", Paths: []string{"/a"}, Updated: "v1"}, "")
	w.wg.Wait()

	if got, want := strings.Join(calls(), ", "), "POST /api/worker/runs running, PATCH /api/worker/runs/r1 failed"; got != want {
		t.Errorf("hub calls %q, want %q: created running, then finished", got, want)
	}
	if got := last(); got.Plan != "p1" || !strings.Contains(got.Error, "policy not set") || got.FinishedAt == "" {
		t.Errorf("final report %+v, want a finished run explaining the policy isn't set", got)
	}
}

func TestSnapshotNowWhileRunningFailsPendingRun(t *testing.T) {
	client, calls, last := fakeHub(t)
	w, err := New(client, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w.running["p1"] = true // a scheduled run is in flight
	w.snapshot(context.Background(), Plan{ID: "p1", Name: "p"}, "pending1")
	w.wg.Wait()

	if got, want := strings.Join(calls(), ", "), "PATCH /api/worker/runs/pending1 failed"; got != want {
		t.Errorf("hub calls %q, want %q, or the pending run waits forever", got, want)
	}
	if !strings.Contains(last().Error, "already running") {
		t.Errorf("error %q, want it to say the plan was already running", last().Error)
	}
}

func TestFinishRetriesWhileHubIsDown(t *testing.T) {
	old := finishRetryDelay
	finishRetryDelay = time.Millisecond
	defer func() { finishRetryDelay = old }()

	for _, tc := range []struct {
		name    string
		failing int // first responses that fail with this status
		status  int
		calls   int
	}{
		{name: "hub restarting", failing: 2, status: http.StatusBadGateway, calls: 3},
		{name: "hub refuses", failing: 1, status: http.StatusBadRequest, calls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			calls := 0
			hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				calls++
				if calls <= tc.failing {
					w.WriteHeader(tc.status)
				}
			}))
			defer hub.Close()
			w, err := New(&Client{BaseURL: hub.URL, Token: "x"}, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			w.finish(context.Background(), Plan{Name: "p"}, "r1", Run{Status: "success"})
			if calls != tc.calls {
				t.Errorf("hub got %d reports, want %d", calls, tc.calls)
			}
		})
	}
}
