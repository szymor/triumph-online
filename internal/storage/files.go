//go:build !js

package storage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Files is a folder with one file for each name.
type Files string

// Open returns the player's own settings folder. It is created when something is saved.
func Open() (Storage, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return Files(filepath.Join(dir, "triumph-online")), nil
}

func (f Files) path(name string) string { return filepath.Join(string(f), name+".json") }

func (f Files) Read(name string) ([]byte, error) {
	data, err := os.ReadFile(f.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

// Write replaces the file in one step, so that a crash cannot leave half of it.
func (f Files) Write(name string, data []byte) error {
	if err := os.MkdirAll(string(f), 0o755); err != nil {
		return err
	}
	tmp := f.path(name) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, f.path(name))
}

func (f Files) Remove(name string) error {
	if err := os.Remove(f.path(name)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
