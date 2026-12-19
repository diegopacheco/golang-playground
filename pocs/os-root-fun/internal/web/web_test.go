package web_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/os-root-fun/internal/files"
	"github.com/diegopacheco/golang-playground/pocs/os-root-fun/internal/web"
)

const secret = "root:x:0:0:temp secret, not a real system file"

func server(t *testing.T) *httptest.Server {
	t.Helper()
	base := t.TempDir()
	www := filepath.Join(base, "srv", "www")
	for _, err := range []error{
		os.MkdirAll(www, 0o755),
		os.MkdirAll(filepath.Join(base, "etc"), 0o755),
		os.WriteFile(filepath.Join(base, "etc", "passwd"), []byte(secret), 0o600),
		os.WriteFile(filepath.Join(www, "hello.txt"), []byte("hello"), 0o644),
		os.Symlink(filepath.Join(base, "etc", "passwd"), filepath.Join(www, "escape")),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	rooted, err := files.OpenRooted(www)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rooted.Close() })
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(web.Routes(logger, files.Naive{Dir: www}, rooted))
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, srv *httptest.Server, path string) (int, string) {
	t.Helper()
	resp, err := srv.Client().Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}

func TestTraversalLeaksThroughNaiveAndIsForbiddenThroughRoot(t *testing.T) {
	srv := server(t)
	tests := []struct {
		name  string
		query string
	}{
		{"plain dot dot", "file=../../etc/passwd"},
		{"percent encoded dot dot", "file=%2e%2e%2f%2e%2e%2fetc%2fpasswd"},
		{"symlink to a file outside the root", "file=escape"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body := get(t, srv, "/naive?"+tt.query)
			if code != http.StatusOK || body != secret {
				t.Fatalf("naive: %d %q, want 200 with the secret to prove the attack is real", code, body)
			}
			code, body = get(t, srv, "/safe?"+tt.query)
			if code != http.StatusForbidden || strings.Contains(body, "root:x") {
				t.Fatalf("safe: %d %q, want 403 without the secret", code, body)
			}
		})
	}
}

func TestSafeRouteServesFilesAndReportsMissingOnes(t *testing.T) {
	srv := server(t)
	tests := []struct {
		name  string
		query string
		code  int
		body  string
	}{
		{"file inside the root is served", "file=hello.txt", http.StatusOK, "hello"},
		{"missing file is 404, not 403", "file=nope.txt", http.StatusNotFound, "not found\n"},
		{"the root folder itself is not a file", "file=.", http.StatusBadRequest, "not a file\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body := get(t, srv, "/safe?"+tt.query)
			if code != tt.code || body != tt.body {
				t.Fatalf("got %d %q, want %d %q", code, body, tt.code, tt.body)
			}
		})
	}
}
