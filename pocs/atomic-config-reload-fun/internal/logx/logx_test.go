package logx

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMiddlewareCorrelationIDReachesEveryLogLine(t *testing.T) {
	tests := []struct {
		name     string
		incoming string
	}{
		{"incoming id is kept so logs join across services", "abc-123"},
		{"missing id is generated so every request is traceable", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := New(&buf, "svc")
			h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				logger.InfoContext(r.Context(), "hit")
			}))
			req := httptest.NewRequest(http.MethodGet, "/config", nil)
			if tt.incoming != "" {
				req.Header.Set(Header, tt.incoming)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			var line map[string]string
			if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
				t.Fatal(err)
			}
			id := rec.Header().Get(Header)
			if id == "" || line["correlation_id"] != id || line["path"] != "/config" || line["service"] != "svc" {
				t.Fatalf("header id %q, log line %v", id, line)
			}
			if tt.incoming != "" && id != tt.incoming {
				t.Fatalf("id %q, want incoming %q", id, tt.incoming)
			}
		})
	}
}
