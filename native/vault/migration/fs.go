package migration

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DirFS is a straightforward FS over one vault directory. It is confined to
// that directory by os.Root, and WriteFile publishes with a same-directory temp
// file plus rename so readers never see a half-written note.
type DirFS struct {
	root *os.Root
}

func NewDirFS(dir string) (*DirFS, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, err
	}
	return &DirFS{root: root}, nil
}

func (f *DirFS) Close() error { return f.root.Close() }

func (f *DirFS) ReadFile(path string) ([]byte, error) {
	return f.root.ReadFile(filepath.FromSlash(path))
}

func (f *DirFS) WriteFile(path string, data []byte) error {
	name := filepath.FromSlash(path)
	dir := filepath.Dir(name)
	if dir != "." {
		if err := f.root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	// Keep the mode an existing note had; a rename otherwise silently widens or
	// narrows permissions.
	perm := os.FileMode(0o644)
	if info, err := f.root.Stat(name); err == nil {
		perm = info.Mode().Perm()
	}
	// A generic temp name keeps long note names under the filesystem's name
	// limit; the rename is still within the same directory, so it stays atomic.
	tmp := filepath.Join(dir, ".muse-tmp-"+strings.ToLower(rand.Text()[:10]))
	file, err := f.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	cleanup := func() {
		_ = file.Close()
		_ = f.root.Remove(tmp)
	}
	if _, err := file.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := file.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := file.Close(); err != nil {
		_ = f.root.Remove(tmp)
		return err
	}
	if err := f.root.Chmod(tmp, perm); err != nil {
		_ = f.root.Remove(tmp)
		return err
	}
	if err := f.root.Rename(tmp, name); err != nil {
		_ = f.root.Remove(tmp)
		return err
	}
	return nil
}

func (f *DirFS) Remove(path string) error {
	return f.root.Remove(filepath.FromSlash(path))
}

// List returns base names, sorted, so journal recovery has a stable order.
func (f *DirFS) List(dir string) ([]string, error) {
	file, err := f.root.Open(filepath.FromSlash(dir))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	entries, err := file.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names, nil
}

func (f *DirFS) MkdirAll(dir string) error {
	return f.root.MkdirAll(filepath.FromSlash(dir), 0o755)
}

var _ FS = (*DirFS)(nil)
