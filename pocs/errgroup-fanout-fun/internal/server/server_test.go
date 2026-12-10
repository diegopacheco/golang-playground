package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

var cfg = Config{FastDelay: 10 * time.Millisecond, SlowDelay: time.Second, SlowEvery: 3, FailID: 4}

func TestHandler(t *testing.T) {
	tests := []struct {
		name   string
		path   string
		status int
		body   string
		took   time.Duration
	}{
		{"fast items answer after the fast delay", "/items/0", http.StatusOK, "item-0", 10 * time.Millisecond},
		{"every third item is slow so there is work to cancel", "/items/2", http.StatusOK, "item-2", time.Second},
		{"the fail item answers fast with 500 so it fails while slow ones are in flight", "/items/4", http.StatusInternalServerError, "item failed\n", 10 * time.Millisecond},
		{"a bad id is rejected", "/items/x", http.StatusBadRequest, "bad item id\n", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				rec := httptest.NewRecorder()
				start := time.Now()
				Handler(cfg).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
				body, _ := io.ReadAll(rec.Body)
				if rec.Code != tt.status || string(body) != tt.body || time.Since(start) != tt.took {
					t.Fatalf("got %d %q after %s, want %d %q after %s", rec.Code, body, time.Since(start), tt.status, tt.body, tt.took)
				}
			})
		})
	}
}

func TestCanceledRequestStopsWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		rec := httptest.NewRecorder()
		start := time.Now()
		Handler(cfg).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/items/2", nil).WithContext(ctx))
		if took := time.Since(start); took != 50*time.Millisecond || rec.Body.Len() != 0 {
			t.Fatalf("slow handler ran %s and wrote %q after cancel, it must stop when the client gives up", took, rec.Body.String())
		}
	})
}

func TestStartServesOnARandomLoopbackPort(t *testing.T) {
	s, err := Start(Handler(Config{FailID: -1}))
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(s.URL + "/items/7")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "item-7" {
		t.Fatalf("body = %q", body)
	}
	if err := s.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
}
