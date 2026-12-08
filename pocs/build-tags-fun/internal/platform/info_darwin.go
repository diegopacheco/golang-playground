package platform

import "path/filepath"

func Name() string {
	return "macOS"
}

func ConfigDir(home string) string {
	return filepath.Join(home, "Library", "Application Support", App)
}
