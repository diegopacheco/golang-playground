//go:build integration

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTagsSwapTheEditionInTheBinary(t *testing.T) {
	tests := []struct {
		name    string
		tags    string
		want    []string
		notWant string
	}{
		{"free build caps projects at 3", "", []string{"edition:  free", "projects: 10 requested, 3 allowed"}, "audit-log"},
		{"pro build lifts the cap and adds features", "pro", []string{"edition:  pro", "projects: 10 requested, 10 allowed", "audit-log"}, "edition:  free"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "app")
			goBuild(t, nil, "-tags", tt.tags, "-o", bin, ".")
			out, err := exec.Command(bin, "-projects", "10").CombinedOutput()
			if err != nil {
				t.Fatalf("run: %v\n%s", err, out)
			}
			for _, w := range tt.want {
				if !strings.Contains(string(out), w) {
					t.Errorf("output misses %q:\n%s", w, out)
				}
			}
			if strings.Contains(string(out), tt.notWant) {
				t.Errorf("output has %q:\n%s", tt.notWant, out)
			}
		})
	}
}

func TestEveryPlatformFileCompiles(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows", "freebsd"} {
		t.Run(goos, func(t *testing.T) {
			env := []string{"GOOS=" + goos, "GOARCH=amd64", "CGO_ENABLED=0"}
			goBuild(t, env, "-o", filepath.Join(t.TempDir(), "app"), ".")
			goBuild(t, env, "-tags", "pro", "-o", filepath.Join(t.TempDir(), "app"), ".")
		})
	}
}

func goBuild(t *testing.T, env []string, args ...string) {
	t.Helper()
	cmd := exec.Command("go", append([]string{"build"}, args...)...)
	cmd.Env = append(os.Environ(), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %v: %v\n%s", args, err, out)
	}
}
