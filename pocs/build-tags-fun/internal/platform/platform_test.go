package platform

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestCompiledFileMatchesGOOS(t *testing.T) {
	home := filepath.Join("/", "home", "someone")
	want := map[string]struct{ name, dir string }{
		"darwin": {"macOS", filepath.Join(home, "Library", "Application Support", App)},
		"linux":  {"Linux", filepath.Join(home, ".config", App)},
	}
	w, ok := want[runtime.GOOS]
	if !ok {
		w = struct{ name, dir string }{"other (" + runtime.GOOS + ")", filepath.Join(home, "."+App)}
	}
	if got := Name(); got != w.name {
		t.Errorf("Name() = %q, want %q: the wrong info_*.go file was compiled", got, w.name)
	}
	if got := ConfigDir(home); got != w.dir {
		t.Errorf("ConfigDir() = %q, want %q", got, w.dir)
	}
}
