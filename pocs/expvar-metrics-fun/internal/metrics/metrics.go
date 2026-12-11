package metrics

import (
	"expvar"
	"net/http"
	"runtime"
	"time"
)

const unmatched = "unmatched"

type Metrics struct {
	Requests expvar.Int
	Errors   expvar.Int
	Routes   expvar.Map
	now      func() time.Time
	start    time.Time
}

func New(now func() time.Time) *Metrics {
	m := &Metrics{now: now, start: now()}
	m.Routes.Init()
	return m
}

func (m *Metrics) Publish() {
	expvar.Publish("requests_total", &m.Requests)
	expvar.Publish("errors_total", &m.Errors)
	expvar.Publish("requests_by_route", &m.Routes)
	expvar.Publish("goroutines", expvar.Func(func() any { return runtime.NumGoroutine() }))
	expvar.Publish("uptime_seconds", expvar.Func(func() any { return m.Uptime().Seconds() }))
}

func (m *Metrics) Uptime() time.Duration {
	return m.now().Sub(m.start)
}

func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &recorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		route := r.Pattern
		if route == "" {
			route = unmatched
		}
		m.Requests.Add(1)
		m.Routes.Add(route, 1)
		if rec.status >= http.StatusBadRequest {
			m.Errors.Add(1)
		}
	})
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
