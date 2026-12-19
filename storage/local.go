package storage

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/ArnabChatterjee20k/potter/debuglog"
)

type Local struct {
	Dir string
}

func (local *Local) path(filename string) string {
	if filepath.IsAbs(filename) {
		return filename
	}
	return filepath.Join(local.Dir, filename)
}

// Path returns where filename would be stored, for showing it in the UI.
func (local *Local) Path(filename string) string {
	return local.path(filename)
}

// Stat reports file info (used to compare a draft's age with its real file).
func (local *Local) Stat(filename string) (fs.FileInfo, error) {
	return os.Stat(local.path(filename))
}

// Remove deletes a file (used to drop a draft once the real file is saved).
func (local *Local) Remove(filename string) error {
	return os.Remove(local.path(filename))
}

func (local *Local) Load(filename string) (string, error) {
	data, err := os.ReadFile(local.path(filename))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (local *Local) Save(filename string, content string) error {
	target := local.path(filename)

	// create the folder (and any parents) on first save
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}

	temp, tempErr := os.CreateTemp(filepath.Dir(target), ".potter-*.tmp")
	if tempErr != nil {
		return tempErr
	}
	// defer runs in backward. so first close then remove
	defer os.Remove(temp.Name())
	defer temp.Close()

	_, err := temp.WriteString(content)
	if err != nil {
		return err
	}

	// CreateTemp makes the file 0600; use normal permissions (ignored on Windows)
	if err := temp.Chmod(0o644); err != nil {
		return err
	}

	if err := temp.Sync(); err != nil {
		return err
	}

	// forcefully closing it first. in windows rename on opened might cause issue
	err = temp.Close()
	if err != nil {
		return err
	}
	return os.Rename(temp.Name(), target)
}

func (local *Local) List(pattern string) ([]string, error) {
	matches, err := filepath.Glob(local.path(pattern))
	if err != nil {
		debuglog.Printf("List %q: %v", local.path(pattern), err)
		return []string{}, err
	}
	debuglog.Printf("List %q: %d matches %v", local.path(pattern), len(matches), matches)
	return matches, nil
}
