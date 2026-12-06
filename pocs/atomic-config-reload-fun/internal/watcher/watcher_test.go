package watcher

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/atomic-config-reload-fun/internal/config"
	"github.com/diegopacheco/golang-playground/pocs/atomic-config-reload-fun/internal/logx"
)

var mtime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func writeConfig(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	mtime = mtime.Add(time.Second)
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func started(t *testing.T) (string, *config.Store, *Watcher) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	writeConfig(t, path, `{"version": 1, "greeting": "hello", "rate_limit": 10}`)
	var s config.Store
	w := New(path, 100*time.Millisecond, &s, logx.New(io.Discard, "test"))
	if _, err := w.Reload(); err != nil {
		t.Fatal(err)
	}
	return path, &s, w
}

func TestValidChangeIsSwappedIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path, s, w := started(t)
		go w.Run(t.Context())
		writeConfig(t, path, `{"version": 2, "greeting": "hi", "rate_limit": 20}`)
		time.Sleep(150 * time.Millisecond)
		synctest.Wait()
		if c := s.Load(); c.Version != 2 || c.Greeting != "hi" {
			t.Fatalf("got %+v, want version 2 after one poll", c)
		}
	})
}

func TestInvalidFileKeepsTheOldConfig(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"truncated json", `{"version": 2, "greet`},
		{"fails validation", `{"version": 2, "greeting": "", "rate_limit": 20}`},
		{"empty file", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				path, s, w := started(t)
				old := s.Load()
				go w.Run(t.Context())
				writeConfig(t, path, tt.body)
				time.Sleep(time.Second)
				synctest.Wait()
				if s.Load() != old {
					t.Fatalf("store now holds %+v, want the old pointer %+v", s.Load(), old)
				}
				writeConfig(t, path, `{"version": 3, "greeting": "back", "rate_limit": 20}`)
				time.Sleep(150 * time.Millisecond)
				synctest.Wait()
				if s.Load().Version != 3 {
					t.Fatalf("version %d, want 3: a rejected file must not stop later reloads", s.Load().Version)
				}
			})
		})
	}
}

func TestWatcherStopsOnCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path, s, w := started(t)
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			w.Run(ctx)
			close(done)
		}()
		cancel()
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("Run still running after ctx cancel")
		}
		writeConfig(t, path, `{"version": 9, "greeting": "late", "rate_limit": 20}`)
		time.Sleep(time.Second)
		synctest.Wait()
		if s.Load().Version != 1 {
			t.Fatalf("version %d, want 1: a stopped watcher must not swap", s.Load().Version)
		}
	})
}
