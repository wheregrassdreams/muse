package searchstore

import (
	"github.com/wheregrassdreams/tarn/platform/atomicfile"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/gofrs/flock"
	"github.com/wheregrassdreams/tarn/search"
)

// VaultSearchStore resolves one persistent search-index directory per vault and opens it
// through search's consumer-owned persistence contract.
type VaultSearchStore struct{ cacheRoot string }

func NewVaultSearchStore(cacheRoot string) (*VaultSearchStore, error) {
	if cacheRoot == "" {
		return nil, errors.New("vaultsearchstore: cache root is required")
	}
	return &VaultSearchStore{cacheRoot: cacheRoot}, nil
}

func (s *VaultSearchStore) Open(root string) (*search.Index, error) {
	canonical, err := vaultSearchCanonicalPath(root)
	if err != nil {
		return nil, err
	}
	key := sha256.Sum256([]byte(canonical))
	dir := filepath.Join(s.cacheRoot, "vaultsearch", hex.EncodeToString(key[:]))
	storage, err := NewVaultSearchFilesystem(dir)
	if err != nil {
		return nil, err
	}
	return search.OpenWithStorage(storage)
}

// NewVaultSearchFilesystem creates a filesystem adapter for a specific persistent index root.
// It is useful for tools that manage an index outside a vault-scoped VaultSearchStore.
func NewVaultSearchFilesystem(root string) (*VaultSearchFilesystem, error) {
	canonical, err := vaultSearchCanonicalPath(root)
	if err != nil {
		return nil, err
	}
	return &VaultSearchFilesystem{root: canonical}, nil
}

// VaultSearchFilesystem implements search.Persistence. Search chooses relative artifact
// names and recovery policy; this adapter performs their OS file operations.
type VaultSearchFilesystem struct{ root string }

func (f *VaultSearchFilesystem) Root() string { return f.root }

func (f *VaultSearchFilesystem) MkdirAll(relative string, perm fs.FileMode) error {
	path, err := f.resolve(relative)
	if err != nil {
		return err
	}
	return os.MkdirAll(path, perm)
}

func (f *VaultSearchFilesystem) Stat(relative string) (fs.FileInfo, error) {
	path, err := f.resolve(relative)
	if err != nil {
		return nil, err
	}
	return os.Stat(path)
}

func (f *VaultSearchFilesystem) ReadFile(relative string) ([]byte, error) {
	path, err := f.resolve(relative)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

func (f *VaultSearchFilesystem) WriteAtomic(relative string, data []byte, perm fs.FileMode) error {
	path, err := f.resolve(relative)
	if err != nil {
		return err
	}
	stage, err := atomicfile.WriteAtomic(path, ".manifest-*.tmp", data, perm)
	if err != nil {
		return fmt.Errorf("%s: %w", stage, err)
	}
	return nil
}

func (f *VaultSearchFilesystem) WriteAndSync(relative string, data []byte, perm fs.FileMode) error {
	path, err := f.resolve(relative)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	closeErr := file.Close()
	return errors.Join(writeErr, syncErr, closeErr)
}

func (f *VaultSearchFilesystem) Rename(oldRelative, newRelative string) error {
	oldPath, err := f.resolve(oldRelative)
	if err != nil {
		return err
	}
	newPath, err := f.resolve(newRelative)
	if err != nil {
		return err
	}
	return os.Rename(oldPath, newPath)
}

func (f *VaultSearchFilesystem) RemoveAndSync(relative string) error {
	path, err := f.resolve(relative)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	syncErr := dir.Sync()
	closeErr := dir.Close()
	return errors.Join(syncErr, closeErr)
}

func (f *VaultSearchFilesystem) TryLock(relative string) (search.Lock, bool, error) {
	path, err := f.resolve(relative)
	if err != nil {
		return nil, false, err
	}
	lock := flock.New(path)
	locked, err := lock.TryLock()
	if err != nil {
		return nil, false, err
	}
	if !locked {
		return nil, false, nil
	}
	return lock, true, nil
}

func (f *VaultSearchFilesystem) resolve(relative string) (string, error) {
	if !filepath.IsLocal(relative) {
		return "", fmt.Errorf("vaultsearchstore: invalid relative path %q", relative)
	}
	return filepath.Join(f.root, relative), nil
}

func vaultSearchCanonicalPath(path string) (string, error) {
	if path == "" {
		return "", errors.New("vaultsearchstore: path is required")
	}
	canonical, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	if resolved, resolveErr := filepath.EvalSymlinks(canonical); resolveErr == nil {
		canonical = resolved
	}
	return canonical, nil
}

var _ search.Persistence = (*VaultSearchFilesystem)(nil)
