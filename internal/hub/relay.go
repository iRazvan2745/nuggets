package hub

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/security"
	"github.com/pocketbase/pocketbase/tools/types"

	"pkg.bar/nuggets/internal/version"
)

// Workers keep one event stream open to the hub (GET /api/worker/events), so the hub can push
// plans and jobs to them without opening ports on their machines. A job's result comes back as
// a POST to /api/worker/jobs/{id}, which the hub pipes into the browser request that asked.

const pingInterval = 30 * time.Second // also the health check interval; isOnline allows 2 minutes

type event struct {
	name string
	data any
}

// conn is one worker's open stream.
type conn struct {
	events chan event
	done   chan struct{} // closed to drop the stream; the worker reconnects
	once   sync.Once
}

func (c *conn) close() { c.once.Do(func() { close(c.done) }) }

// job is a browser request waiting for a worker's reply.
type job struct {
	instance string
	replies  chan *http.Request // the worker's POST; buffered, so the worker never blocks on it
	gone     chan struct{}      // closed when the browser side stops waiting
	answered chan struct{}      // closed once the reply body has been piped out
}

type relay struct {
	mu    sync.Mutex
	conns map[string]*conn // instance id -> its live stream
	jobs  map[string]*job
}

func newRelay() *relay {
	return &relay{conns: map[string]*conn{}, jobs: map[string]*job{}}
}

// send queues an event for an instance; false if it isn't connected. Never blocks:
// a worker too slow to drain its buffer is dropped, and gets fresh plans on reconnect.
func (r *relay) send(instance string, ev event) bool {
	r.mu.Lock()
	c := r.conns[instance]
	r.mu.Unlock()
	if c == nil {
		return false
	}
	select {
	case c.events <- ev:
		return true
	default:
		c.close()
		return false
	}
}

func (r *relay) connected(instance string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.conns[instance] != nil
}

// drop closes an instance's stream, if it has one.
func (r *relay) drop(instance string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c := r.conns[instance]; c != nil {
		c.close()
	}
}

// connectedIDs lists the instances with a live stream.
func (r *relay) connectedIDs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]string, 0, len(r.conns))
	for id := range r.conns {
		ids = append(ids, id)
	}
	return ids
}

// pushPlans sends every connected worker its current plans, after any plan or repository change.
func (r *relay) pushPlans(app core.App) {
	for _, id := range r.connectedIDs() {
		plans, err := instancePlans(app, id)
		if err != nil {
			app.Logger().Error("push plans", "instance", id, "error", err)
			continue
		}
		r.send(id, event{"plans", plans})
	}
}

// events is a worker's stream: its plans first, then pushed events, with a ping that doubles as the health check.
func (r *relay) events(e *core.RequestEvent) error {
	inst, err := authInstance(e)
	if err != nil {
		return err
	}
	// the server's WriteTimeout (5 min) would cut the stream
	if err := http.NewResponseController(e.Response).SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	plans, err := instancePlans(e.App, inst.Id)
	if err != nil {
		return err
	}

	c := &conn{events: make(chan event, 16), done: make(chan struct{})}
	r.mu.Lock()
	if old := r.conns[inst.Id]; old != nil {
		old.close() // newest connection wins, e.g. after a restart the hub hasn't noticed yet
	}
	r.conns[inst.Id] = c
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		if r.conns[inst.Id] == c {
			delete(r.conns, inst.Id)
		}
		r.mu.Unlock()
	}()

	h := e.Response.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // nginx would buffer the stream
	write := func(name string, data any) error {
		b, err := json.Marshal(data)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(e.Response, "event: %s\ndata: %s\n\n", name, b); err != nil {
			return err
		}
		return e.Flush()
	}
	if err := heartbeat(e.App, inst.Id); err != nil {
		return err
	}
	// the worker's build, to spot outdated instances; workers from before this send none
	if v := e.Request.Header.Get(version.Header); v != inst.GetString("version") {
		if _, err := e.App.NonconcurrentDB().Update("instances", dbx.Params{"version": v}, dbx.HashExp{"id": inst.Id}).Execute(); err != nil {
			return err
		}
	}
	// before plans: the worker names its kopia snapshot source after its instance, so it waits for this
	if err := write("hello", map[string]string{"instance": inst.Id}); err != nil {
		return nil // worker went away
	}
	if err := write("plans", plans); err != nil {
		return nil
	}
	// a worker that just started has lost whatever it was running
	if e.Request.URL.Query().Get("fresh") != "" {
		if err := abandonRuns(e.App, inst.Id); err != nil {
			e.App.Logger().Error("abandon runs", "instance", inst.Id, "error", err)
		}
	}
	// snapshot-now requests it hasn't picked up yet, e.g. sent just before a disconnect
	pending, err := e.App.FindRecordsByFilter("runs", "instance = {:i} && status = 'pending'", "startedAt", 0, 0, dbx.Params{"i": inst.Id})
	if err != nil {
		return err
	}
	for _, run := range pending {
		if err := write("snapshot", map[string]string{"plan": run.GetString("plan"), "run": run.Id}); err != nil {
			return nil
		}
	}

	ping := time.NewTicker(pingInterval)
	defer ping.Stop()
	for {
		select {
		case <-e.Request.Context().Done():
			return nil
		case <-c.done:
			return nil
		case <-ping.C:
			if err := heartbeat(e.App, inst.Id); err != nil {
				e.App.Logger().Error("heartbeat", "instance", inst.Id, "error", err)
			}
			if err := write("ping", nil); err != nil {
				return nil
			}
		case ev := <-c.events:
			if err := write(ev.name, ev.data); err != nil {
				return nil
			}
		}
	}
}

var errOffline = errors.New("instance is offline")

// ask sends a job to an instance and waits for its reply, which the caller must pipe out and then finish.
func (r *relay) ask(e *core.RequestEvent, instance string, payload map[string]any, timeout time.Duration) (reply *http.Request, finish func(), err error) {
	id := security.RandomString(24)
	j := &job{instance: instance, replies: make(chan *http.Request, 1), gone: make(chan struct{}), answered: make(chan struct{})}
	r.mu.Lock()
	r.jobs[id] = j
	r.mu.Unlock()
	done := func() {
		r.mu.Lock()
		delete(r.jobs, id)
		r.mu.Unlock()
		close(j.gone)
	}

	payload["id"] = id
	if !r.send(instance, event{"job", payload}) {
		done()
		return nil, nil, errOffline
	}
	select {
	case reply := <-j.replies:
		return reply, func() { close(j.answered); done() }, nil
	case <-e.Request.Context().Done():
		done()
		return nil, nil, e.Request.Context().Err()
	case <-time.After(timeout):
		done()
		return nil, nil, errors.New("the worker didn't answer in time")
	}
}

// reply receives a worker's answer to a job and holds the request open while the browser side reads it.
func (r *relay) reply(e *core.RequestEvent) error {
	inst, err := authInstance(e)
	if err != nil {
		return err
	}
	r.mu.Lock()
	j := r.jobs[e.Request.PathValue("id")]
	r.mu.Unlock()
	if j == nil || j.instance != inst.Id {
		return e.NotFoundError("job not found", nil)
	}
	// big downloads take longer than the server's ReadTimeout (5 min)
	if err := http.NewResponseController(e.Response).SetReadDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	select {
	case j.replies <- e.Request:
	default:
		return e.BadRequestError("job already answered", nil)
	}
	select {
	case <-j.answered:
	case <-j.gone:
	case <-e.Request.Context().Done():
	}
	return e.NoContent(http.StatusNoContent)
}

// pipe writes a worker's reply out as the browser response; a reply marked as an error becomes a 502.
func pipe(e *core.RequestEvent, reply *http.Request, headers map[string]string) error {
	if reply.Header.Get("X-Nuggets-Error") != "" {
		msg, _ := io.ReadAll(io.LimitReader(reply.Body, 4000))
		return e.Error(http.StatusBadGateway, string(msg), nil)
	}
	if err := http.NewResponseController(e.Response).SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	h := e.Response.Header()
	for k, v := range headers {
		h.Set(k, v)
	}
	h.Set("Content-Type", reply.Header.Get("Content-Type"))
	// with the length set, a reply cut short ends the browser's download as failed, not as a truncated file
	if reply.ContentLength >= 0 {
		h.Set("Content-Length", fmt.Sprint(reply.ContentLength))
	}
	e.Response.WriteHeader(http.StatusOK)
	_, err := io.Copy(e.Response, reply.Body)
	return err
}

// abandonRuns fails an instance's running runs; its worker restarted, so they'll never finish.
func abandonRuns(app core.App, instance string) error {
	runs, err := app.FindRecordsByFilter("runs", "instance = {:i} && status = 'running'", "", 0, 0, dbx.Params{"i": instance})
	if err != nil {
		return err
	}
	for _, run := range runs {
		run.Set("status", "failed")
		run.Set("error", "the worker restarted before this run finished")
		run.Set("finishedAt", types.NowDateTime())
		if err := app.Save(run); err != nil {
			return err
		}
	}
	return nil
}
