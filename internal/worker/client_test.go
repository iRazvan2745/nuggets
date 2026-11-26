package worker

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClientTimesOutOnHungHub(t *testing.T) {
	hung := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body) // read the body, or the server never notices the client leaving
		<-r.Context().Done()
	}))
	defer hung.Close()

	old := requestTimeout
	requestTimeout = 100 * time.Millisecond
	defer func() { requestTimeout = old }()

	start := time.Now()
	_, err := (&Client{BaseURL: hung.URL, Token: "x"}).ReportRun(context.Background(), Run{})
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("took %v, timeout not applied", d)
	}
}

func TestReadEvents(t *testing.T) {
	stream := ": comment\n\nevent: plans\ndata: [1,\ndata: 2]\n\nevent: ping\ndata: null\n\n" +
		"event: job\ndata: {\"id\":\"x\"}\n\nevent: cut"
	var got []string
	err := readEvents(strings.NewReader(stream), func(name string, data []byte) {
		got = append(got, name+"="+string(data))
	})
	if want := "plans=[1,\n2] ping=null job={\"id\":\"x\"}"; strings.Join(got, " ") != want {
		t.Errorf("events %q, want %q", strings.Join(got, " "), want)
	}
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("end of stream gave %v, want ErrUnexpectedEOF so the worker reconnects", err)
	}
}

func TestEventsDropsSilentStream(t *testing.T) {
	silent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer silent.Close()
	old := streamIdle
	streamIdle = 100 * time.Millisecond
	defer func() { streamIdle = old }()

	start := time.Now()
	err := (&Client{BaseURL: silent.URL, Token: "x"}).Events(context.Background(), false, func(string, []byte) {})
	if err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("got %v after %v, want an error soon after the stream went quiet", err, time.Since(start))
	}
}

func TestEventsKeepsStreamWhileWorkerIsBusy(t *testing.T) {
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, name := range []string{"plans", "ping"} {
			w.Write([]byte("event: " + name + "\ndata: null\n\n"))
			w.(http.Flusher).Flush()
			time.Sleep(50 * time.Millisecond)
		}
		<-r.Context().Done()
	}))
	defer hub.Close()
	old := streamIdle
	streamIdle = 150 * time.Millisecond
	defer func() { streamIdle = old }()

	var got []string
	(&Client{BaseURL: hub.URL, Token: "x"}).Events(context.Background(), false, func(name string, _ []byte) {
		got = append(got, name)
		if name == "plans" {
			time.Sleep(300 * time.Millisecond) // a slow reconcile, longer than streamIdle
		}
	})
	if strings.Join(got, ",") != "plans,ping" {
		t.Errorf("got events %v; a busy worker shouldn't count as a silent hub", got)
	}
}
