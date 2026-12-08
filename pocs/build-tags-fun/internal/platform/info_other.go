//go:build !darwin && !linux

package platform

import (
	"path/filepath"
	"runtime"
)

func Name() string {
	return "other (" + runtime.GOOS + ")"
}

func ConfigDir(home string) string {
	return filepath.Join(home, "."+App)
}
