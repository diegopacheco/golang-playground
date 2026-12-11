package logx

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMiddlewareKeepsOrCreatesTheCorrelationID(t *testing.T) {
	tests := []struct {
		name     string
		incoming string
	}{
		{"an incoming id is kept so calls can be traced across services", "abc-123"},
		{"a missing id is created so every log line has one", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var seen Fields
			h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seen = From(r.Context())
			}))
			req := httptest.NewRequest(http.MethodGet, "/orders/1", nil)
			if tt.incoming != "" {
				req.Header.Set(Header, tt.incoming)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			got := rec.Header().Get(Header)
			if got == "" || (tt.incoming != "" && got != tt.incoming) {
				t.Fatalf("response %s = %q, incoming %q", Header, got, tt.incoming)
			}
			if seen.CorrelationID != got || seen.Path != "/orders/1" {
				t.Fatalf("context fields %+v do not match header %q", seen, got)
			}
		})
	}
}

func TestLoggerAddsContextFieldsToEveryLine(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, "svc").With("k", "v")
	ctx := With(t.Context(), Fields{CorrelationID: "cid-9", Path: "/orders"})
	logger.InfoContext(ctx, "order created")
	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("log line is not JSON: %v: %s", err, buf.String())
	}
	want := map[string]string{"correlation_id": "cid-9", "path": "/orders", "service": "svc", "k": "v", "msg": "order created"}
	for k, v := range want {
		if line[k] != v {
			t.Errorf("%s = %v, want %q", k, line[k], v)
		}
	}
}
