package httpc

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			fmt.Fprint(w, "hello")
		case "/slow":
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		default:
			http.Error(w, "boom", http.StatusInternalServerError)
		}
	}))
	defer srv.Close()
	client := New(srv.URL, 100*time.Millisecond)

	tests := []struct {
		name    string
		path    string
		want    string
		wantErr func(error) bool
	}{
		{"a 200 returns the body so the fan-out can keep it", "/ok", "hello", func(err error) bool { return err == nil }},
		{"a non 200 is an error so errgroup cancels the others", "/fail", "", func(err error) bool { return errors.Is(err, ErrStatus) }},
		{"the client timeout stops a hung server from blocking forever", "/slow", "", isTimeout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := client.Get(t.Context(), tt.path)
			if !tt.wantErr(err) || got != tt.want {
				t.Fatalf("Get(%s) = %q, %v", tt.path, got, err)
			}
		})
	}
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}
