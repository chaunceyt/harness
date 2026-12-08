package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// drainEvents collects events until the channel closes.
func drainEvents(t *testing.T, ch <-chan Event) []Event {
	t.Helper()
	var out []Event
	for e := range ch {
		out = append(out, e)
	}
	return out
}

// shortBody declares a body far larger than it delivers and returns early,
// so the client's body read fails with io.ErrUnexpectedEOF mid-stream.
func shortBody(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Content-Length", "4096")
	_, _ = fmt.Fprint(w, "data: {}\r\n\r\n")
}

func completeBody(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\r\n\r\ndata: [DONE]\r\n\r\n")
}

// emittedThenTruncatedBody delivers one complete content chunk, then closes
// early against an over-declared body length.
func emittedThenTruncatedBody(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Content-Length", "4096")
	_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\r\n\r\n")
}

func newSupervisedClient(t *testing.T, baseURL string) *OpenAIClient {
	t.Helper()
	c, err := NewOpenAI(baseURL, "", "", RetryConfig{
		Attempts:  3,
		BaseDelay: time.Millisecond,
		MaxDelay:  3 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestOpenAIStreamRetriesPreEmissionTruncation(t *testing.T) {
	var reqs int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if atomic.AddInt32(&reqs, 1) == 1 {
			shortBody(w)
			return
		}
		completeBody(w)
	}))
	defer srv.Close()

	c := newSupervisedClient(t, srv.URL)
	events, err := c.Stream(context.Background(), Request{Model: "m", Messages: []Message{{Role: RoleUser, Text: "hi"}}})
	if err != nil {
		t.Fatal(err)
	}
	evs := drainEvents(t, events)
	var (
		done   int
		errEv  int
		deltas []string
	)
	for _, e := range evs {
		switch e.Type {
		case EventDone:
			done++
		case EventError:
			errEv++
		case EventTextDelta:
			deltas = append(deltas, e.Text)
		}
	}
	if got := atomic.LoadInt32(&reqs); got != 2 {
		t.Fatalf("server saw %d attempts, want 2", got)
	}
	if done != 1 || errEv != 0 {
		t.Fatalf("events = %+v", evs)
	}
	if strings.Join(deltas, "") != "ok" {
		t.Fatalf("deltas = %q, want the retry's completion", deltas)
	}
}

func TestOpenAIStreamNoRetryAfterEmission(t *testing.T) {
	var reqs int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&reqs, 1)
		emittedThenTruncatedBody(w)
	}))
	defer srv.Close()

	c := newSupervisedClient(t, srv.URL)
	events, err := c.Stream(context.Background(), Request{Model: "m", Messages: []Message{{Role: RoleUser, Text: "hi"}}})
	if err != nil {
		t.Fatal(err)
	}
	evs := drainEvents(t, events)
	if got := atomic.LoadInt32(&reqs); got != 1 {
		t.Fatalf("server saw %d attempts, want 1 (no retry after emission)", got)
	}
	var errEv int
	for _, e := range evs {
		if e.Type == EventError {
			errEv++
		}
	}
	if errEv != 1 {
		t.Fatalf("events = %+v", evs)
	}
}

func TestOpenAIStreamExhaustionSurfaces(t *testing.T) {
	var reqs int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&reqs, 1)
		shortBody(w)
	}))
	defer srv.Close()

	c := newSupervisedClient(t, srv.URL)
	events, err := c.Stream(context.Background(), Request{Model: "m", Messages: []Message{{Role: RoleUser, Text: "hi"}}})
	if err != nil {
		t.Fatal(err)
	}
	evs := drainEvents(t, events)
	if got := atomic.LoadInt32(&reqs); got != 3 {
		t.Fatalf("server saw %d attempts, want 3 (full budget)", got)
	}
	var lastErr error
	for _, e := range evs {
		if e.Type == EventError {
			lastErr = e.Err
		}
	}
	if lastErr == nil {
		t.Fatalf("no EventError surfaced: %+v", evs)
	}
	if !strings.Contains(lastErr.Error(), "failed after 3 attempts") {
		t.Errorf("exhaustion error = %v", lastErr)
	}
	if !errors.Is(lastErr, io.ErrUnexpectedEOF) {
		t.Errorf("exhaustion error does not unwrap to the transient cause: %v", lastErr)
	}
}
