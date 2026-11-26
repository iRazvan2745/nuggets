package worker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientTimesOutOnHungHub(t *testing.T) {
	hung := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer hung.Close()

	old := requestTimeout
	requestTimeout = 100 * time.Millisecond
	defer func() { requestTimeout = old }()

	start := time.Now()
	_, err := (&Client{BaseURL: hung.URL, Token: "x"}).Plans(context.Background())
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("took %v, timeout not applied", d)
	}
}
