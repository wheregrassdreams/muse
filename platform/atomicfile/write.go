// Package atomicfile writes files through a synced temporary file in the
// destination directory, then atomically renames it into place.
package atomicfile

import (
	"io/fs"
	"os"
	"path/filepath"
)

// AtomicStage identifies which step of an atomic write failed. It lets adapters
// retain their established error context without wrapping the underlying error.
type AtomicStage string

const (
	CreateTemp AtomicStage = "create temporary file"
	ChmodTemp  AtomicStage = "set temporary file mode"
	WriteTemp  AtomicStage = "write temporary file"
	SyncTemp   AtomicStage = "sync temporary file"
	CloseTemp  AtomicStage = "close temporary file"
	RenameFile AtomicStage = "replace file"
)

// WriteAtomic stores data at path using a temporary file matching pattern. The
// temporary file is created beside path to keep the final rename on one volume.
// The caller is responsible for creating the destination directory.
// It returns the failed stage alongside the original error, unwrapped.
func WriteAtomic(path, pattern string, data []byte, perm fs.FileMode) (AtomicStage, error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), pattern)
	if err != nil {
		return CreateTemp, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return ChmodTemp, err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return WriteTemp, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return SyncTemp, err
	}
	if err := tmp.Close(); err != nil {
		return CloseTemp, err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return RenameFile, err
	}
	return "", nil
}
