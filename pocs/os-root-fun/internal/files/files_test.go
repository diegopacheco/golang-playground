package files

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

const secret = "root:x:0:0:temp secret, not a real system file"

func layout(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	www := filepath.Join(base, "srv", "www")
	must(t, os.MkdirAll(filepath.Join(www, "docs"), 0o755))
	must(t, os.MkdirAll(filepath.Join(base, "etc"), 0o755))
	must(t, os.WriteFile(filepath.Join(base, "etc", "passwd"), []byte(secret), 0o600))
	must(t, os.WriteFile(filepath.Join(www, "hello.txt"), []byte("hello"), 0o644))
	must(t, os.WriteFile(filepath.Join(www, "docs", "readme.txt"), []byte("readme"), 0o644))
	must(t, os.Symlink(filepath.Join(base, "etc", "passwd"), filepath.Join(www, "escape")))
	must(t, os.Symlink("../hello.txt", filepath.Join(www, "docs", "inside")))
	return www
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type opener interface {
	Open(name string) (*os.File, error)
}

func read(o opener, name string) (string, error) {
	f, err := o.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	return string(b), err
}

func TestRootBlocksEscapesThatTheNaiveJoinAllows(t *testing.T) {
	www := layout(t)
	rooted, err := OpenRooted(www)
	must(t, err)
	t.Cleanup(func() { rooted.Close() })
	naive := Naive{Dir: www}

	tests := []struct {
		name string
		path string
	}{
		{"dot dot climbs out of the root", "../../etc/passwd"},
		{"dot dot hidden after a real folder", "docs/../../../etc/passwd"},
		{"symlink inside the root points outside", "escape"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := read(naive, tt.path)
			if err != nil || got != secret {
				t.Fatalf("naive read %q = %q, %v: the naive version should leak the secret", tt.path, got, err)
			}
			got, err = read(rooted, tt.path)
			if err == nil {
				t.Fatalf("rooted read %q leaked %q", tt.path, got)
			}
		})
	}
}

func TestRootStillServesFilesInsideIt(t *testing.T) {
	www := layout(t)
	rooted, err := OpenRooted(www)
	must(t, err)
	t.Cleanup(func() { rooted.Close() })

	tests := []struct {
		name string
		path string
		want string
	}{
		{"plain file", "hello.txt", "hello"},
		{"nested file", "docs/readme.txt", "readme"},
		{"dot dot that stays inside", "docs/../hello.txt", "hello"},
		{"symlink that stays inside", "docs/inside", "hello"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := read(rooted, tt.path)
			if err != nil || got != tt.want {
				t.Fatalf("rooted read %q = %q, %v, want %q", tt.path, got, err, tt.want)
			}
		})
	}
}
