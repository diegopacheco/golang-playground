package files

import (
	"fmt"
	"os"
	"path/filepath"
)

type Naive struct {
	Dir string
}

func (n Naive) Open(name string) (*os.File, error) {
	return os.Open(filepath.Join(n.Dir, name))
}

type Rooted struct {
	root *os.Root
}

func OpenRooted(dir string) (*Rooted, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open root %s: %w", dir, err)
	}
	return &Rooted{root: root}, nil
}

func (r *Rooted) Open(name string) (*os.File, error) {
	return r.root.Open(name)
}

func (r *Rooted) Close() error {
	return r.root.Close()
}
