package metrics

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

func TestMiddlewareCountsRequestsErrorsAndRoutes(t *testing.T) {
	m := New(time.Now)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ok", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("GET /fail", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	h := m.Middleware(mux)
	for _, path := range []string{"/ok", "/ok", "/fail", "/nope"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}

	tests := []struct {
		name string
		got  int64
		want int64
	}{
		{"every request is counted", m.Requests.Value(), 4},
		{"500 and 404 count as errors, 200 does not", m.Errors.Value(), 2},
		{"route key is the mux pattern, not the raw path", routeCount(m, "GET /ok"), 2},
		{"failing route has its own key", routeCount(m, "GET /fail"), 1},
		{"paths with no route share one key so the map stays small", routeCount(m, unmatched), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %d, want %d", tt.got, tt.want)
			}
		})
	}
}

func TestUptimeFollowsTheClock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := New(time.Now)
		time.Sleep(90 * time.Second)
		if got := m.Uptime(); got != 90*time.Second {
			t.Fatalf("Uptime() = %s, want 90s", got)
		}
	})
}

func routeCount(m *Metrics, key string) int64 {
	v, ok := m.Routes.Get(key).(interface{ Value() int64 })
	if !ok {
		return 0
	}
	return v.Value()
}
