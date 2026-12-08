package platform

import "path/filepath"

func Name() string {
	return "Linux"
}

func ConfigDir(home string) string {
	return filepath.Join(home, ".config", App)
}
