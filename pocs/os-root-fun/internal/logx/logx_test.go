package logx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMiddlewareKeepsOrCreatesTheCorrelationID(t *testing.T) {
	tests := []struct {
		name     string
		incoming string
	}{
		{"an upstream id is kept so logs join across services", "upstream-id"},
		{"a missing id is created so every request is traceable", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var seen Fields
			h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seen = From(r.Context())
			}))
			req := httptest.NewRequest(http.MethodGet, "/path", nil)
			if tt.incoming != "" {
				req.Header.Set(Header, tt.incoming)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if seen.CorrelationID == "" || seen.Path != "/path" {
				t.Fatalf("fields = %+v, want correlation id and path in the context", seen)
			}
			if tt.incoming != "" && seen.CorrelationID != tt.incoming {
				t.Fatalf("correlation id = %q, want %q", seen.CorrelationID, tt.incoming)
			}
			if rec.Header().Get(Header) != seen.CorrelationID {
				t.Fatal("response header must echo the correlation id")
			}
		})
	}
}
