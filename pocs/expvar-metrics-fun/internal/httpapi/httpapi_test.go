package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/expvar-metrics-fun/internal/logx"
	"github.com/diegopacheco/golang-playground/pocs/expvar-metrics-fun/internal/metrics"
	"github.com/diegopacheco/golang-playground/pocs/expvar-metrics-fun/internal/order"
)

var (
	published = metrics.New(time.Now)
	client    = &http.Client{Timeout: 5 * time.Second}
)

func TestMain(m *testing.M) {
	published.Publish()
	os.Exit(m.Run())
}

type vars struct {
	Requests   int64            `json:"requests_total"`
	Errors     int64            `json:"errors_total"`
	Routes     map[string]int64 `json:"requests_by_route"`
	Goroutines int              `json:"goroutines"`
	Uptime     float64          `json:"uptime_seconds"`
}

func newServer(t *testing.T, store orderStore) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(Router(store, logx.New(io.Discard, "test"), published))
	t.Cleanup(srv.Close)
	return srv
}

func do(t *testing.T, method, url, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func readVars(t *testing.T, base string) vars {
	t.Helper()
	var v vars
	if err := json.NewDecoder(do(t, http.MethodGet, base+"/debug/vars", "").Body).Decode(&v); err != nil {
		t.Fatalf("decode /debug/vars: %v", err)
	}
	return v
}

func TestRoutesAndCountersMove(t *testing.T) {
	srv := newServer(t, order.NewStore())
	before := readVars(t, srv.URL)

	created := do(t, http.MethodPost, srv.URL+"/orders", `{"item":"book","quantity":2}`)
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("POST /orders = %d, want 201", created.StatusCode)
	}
	var o order.Order
	if err := json.NewDecoder(created.Body).Decode(&o); err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		method, path, body string
		want               int
	}{
		{http.MethodGet, created.Header.Get("Location"), "", http.StatusOK},
		{http.MethodGet, "/orders/ord-999", "", http.StatusNotFound},
		{http.MethodPost, "/orders", `{"item":"","quantity":0}`, http.StatusBadRequest},
		{http.MethodPost, "/orders", `not json`, http.StatusBadRequest},
		{http.MethodDelete, "/orders/" + o.ID, "", http.StatusMethodNotAllowed},
	}
	for _, s := range steps {
		if got := do(t, s.method, srv.URL+s.path, s.body).StatusCode; got != s.want {
			t.Fatalf("%s %s = %d, want %d", s.method, s.path, got, s.want)
		}
	}
	after := readVars(t, srv.URL)

	checks := []struct {
		name      string
		got, want int64
	}{
		{"every request is counted, including the first /debug/vars read", after.Requests - before.Requests, 7},
		{"404, two 400s and 405 are errors", after.Errors - before.Errors, 4},
		{"POST /orders has its own key", after.Routes["POST /orders"] - before.Routes["POST /orders"], 3},
		{"GET /orders/{id} groups every id under one key", after.Routes["GET /orders/{id}"] - before.Routes["GET /orders/{id}"], 2},
		{"405 matches no pattern", after.Routes["unmatched"] - before.Routes["unmatched"], 1},
	}
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Errorf("delta = %d, want %d", c.got, c.want)
			}
		})
	}
	if after.Goroutines < 1 || after.Uptime <= 0 {
		t.Errorf("expvar.Func values not exposed: goroutines=%d uptime=%v", after.Goroutines, after.Uptime)
	}
}

func TestResponsesCarryTheCorrelationID(t *testing.T) {
	srv := newServer(t, order.NewStore())
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/orders/ord-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(logx.Header, "trace-42")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got := resp.Header.Get(logx.Header); got != "trace-42" {
		t.Fatalf("%s = %q, want trace-42", logx.Header, got)
	}
	if got := do(t, http.MethodGet, srv.URL+"/orders/ord-1", "").Header.Get(logx.Header); got == "" {
		t.Fatal("no correlation id generated for a request without one")
	}
}

type failingStore struct{}

func (failingStore) Create(context.Context, order.Order) (order.Order, error) {
	return order.Order{}, errors.New("disk full")
}

func (failingStore) Get(context.Context, string) (order.Order, error) {
	return order.Order{}, errors.New("disk full")
}

func TestUnknownStoreErrorsBecome500AndCountAsErrors(t *testing.T) {
	srv := newServer(t, failingStore{})
	before := published.Errors.Value()
	if got := do(t, http.MethodGet, srv.URL+"/orders/ord-1", "").StatusCode; got != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", got)
	}
	if got := published.Errors.Value() - before; got != 1 {
		t.Fatalf("errors_total moved by %d, want 1", got)
	}
}
