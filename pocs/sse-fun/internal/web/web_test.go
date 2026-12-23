package web_test

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/sse-fun/internal/hub"
	"github.com/diegopacheco/golang-playground/pocs/sse-fun/internal/web"
)

type stream struct {
	mu     sync.Mutex
	header http.Header
	body   bytes.Buffer
	sent   string
}

func (s *stream) Header() http.Header { return s.header }

func (s *stream) WriteHeader(int) {}

func (s *stream) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.body.Write(p)
}

func (s *stream) Flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = s.body.String()
}

func (s *stream) flushed() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sent
}

func quiet() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func publish(t *testing.T, routes http.Handler, body string) int {
	t.Helper()
	rec := httptest.NewRecorder()
	routes.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/publish", strings.NewReader(body)))
	return rec.Code
}

func TestSubscriberGetsPublishedMessageFlushedAndDisconnectUnregistersIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := hub.New(8)
		routes := web.Routes(quiet(), h)
		ctx, disconnect := context.WithCancel(t.Context())
		w := &stream{header: http.Header{}}
		done := make(chan struct{})
		go func() {
			routes.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/events", nil).WithContext(ctx))
			close(done)
		}()
		synctest.Wait()
		if h.Count() != 1 {
			t.Fatalf("clients = %d after connect, want 1", h.Count())
		}
		if got := w.Header().Get("Content-Type"); got != "text/event-stream" {
			t.Fatalf("Content-Type = %q, want text/event-stream", got)
		}

		if code := publish(t, routes, `{"message":"hello sse"}`); code != http.StatusAccepted {
			t.Fatalf("publish status = %d, want 202", code)
		}
		synctest.Wait()
		want := ": connected\n\nid: 1\nevent: message\ndata: hello sse\n\n"
		if got := w.flushed(); got != want {
			t.Fatalf("flushed stream = %q, want %q", got, want)
		}

		disconnect()
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("handler still running after the client went away")
		}
		if h.Count() != 0 {
			t.Fatalf("clients = %d after disconnect, want 0", h.Count())
		}
	})
}

func TestPublishRejectsBadInputWithoutBroadcasting(t *testing.T) {
	h := hub.New(8)
	routes := web.Routes(quiet(), h)
	ch, unsubscribe := h.Subscribe()
	defer unsubscribe()
	tests := []struct {
		name string
		body string
	}{
		{"not json", "hello"},
		{"empty message", `{"message":"  "}`},
		{"over the size limit", `{"message":"` + strings.Repeat("x", 2048) + `"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if code := publish(t, routes, tt.body); code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", code)
			}
		})
	}
	if len(ch) != 0 {
		t.Fatalf("%d events broadcast for rejected input", len(ch))
	}
}

func TestFormatSplitsMultilineDataSoTheBrowserKeepsTheNewlines(t *testing.T) {
	var b bytes.Buffer
	if err := web.Format(&b, hub.Event{ID: 7, Kind: "message", Data: "a\nb"}); err != nil {
		t.Fatal(err)
	}
	if want := "id: 7\nevent: message\ndata: a\ndata: b\n\n"; b.String() != want {
		t.Fatalf("got %q, want %q", b.String(), want)
	}
}

func TestEventsReachARealHTTPClientWithoutBuffering(t *testing.T) {
	h := hub.New(8)
	srv := httptest.NewServer(web.Routes(quiet(), h))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewReader(resp.Body)
	if line, err := lines.ReadString('\n'); err != nil || line != ": connected\n" {
		t.Fatalf("first line = %q, %v", line, err)
	}
	h.Publish("message", "over the wire")
	var got []string
	for len(got) < 4 {
		line, err := lines.ReadString('\n')
		if err != nil {
			t.Fatalf("read stream: %v", err)
		}
		if line != "\n" || len(got) > 0 {
			got = append(got, line)
		}
	}
	if strings.Join(got, "") != "id: 1\nevent: message\ndata: over the wire\n\n" {
		t.Fatalf("got %q", got)
	}
	resp.Body.Close()
	deadline := time.Now().Add(2 * time.Second)
	for h.Count() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if h.Count() != 0 {
		t.Fatalf("clients = %d after the client closed the stream, want 0", h.Count())
	}
}
