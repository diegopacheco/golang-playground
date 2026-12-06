package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/atomic-config-reload-fun/internal/config"
	"github.com/diegopacheco/golang-playground/pocs/atomic-config-reload-fun/internal/logx"
)

func get(t *testing.T, h http.Handler) config.Config {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/config", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var c config.Config
	if err := json.NewDecoder(rec.Body).Decode(&c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestGetConfigServesWhateverIsCurrentNow(t *testing.T) {
	var s config.Store
	s.Store(&config.Config{Version: 1, Greeting: "hello", RateLimit: 10})
	h := Routes(&s, logx.New(io.Discard, "test"))
	if c := get(t, h); c.Version != 1 {
		t.Fatalf("version %d, want 1", c.Version)
	}
	s.Store(&config.Config{Version: 2, Greeting: "hi", RateLimit: 10})
	if c := get(t, h); c.Version != 2 || c.Greeting != "hi" {
		t.Fatalf("got %+v, want version 2 without restarting the handler", c)
	}
}

func TestOnlyGetIsAllowed(t *testing.T) {
	var s config.Store
	s.Store(&config.Config{Version: 1})
	rec := httptest.NewRecorder()
	Routes(&s, logx.New(io.Discard, "test")).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/config", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status %d, want 405: config changes only come from the file", rec.Code)
	}
}
