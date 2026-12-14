// Package placestore persists one JSON file per vault's remembered note
// places. It is a disposable cache: the file can be deleted at any time and
// the app rebuilds it as notes are left.
package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	workspaceapp "github.com/wheregrassdreams/tarn/workspace"
)

const (
	// FormatVersion is bumped when the file's meaning changes. A file from
	// another version is ignored rather than guessed at.
	FormatVersion = 1
	dirName       = "places"
)

type file struct {
	Version int                     `json:"version"`
	Root    string                  `json:"root"`
	Entries []workspaceapp.Position `json:"entries"`
}

// PlaceStore owns the places directory under the Muse cache root. One file exists
// per vault root: the file name is the hash of the root and the JSON repeats
// the root, so two vaults never share a place.
type PlaceStore struct {
	dir string
}

var _ workspaceapp.PlaceRepository = (*PlaceStore)(nil)

func NewPlaceStore(cacheRoot string) (*PlaceStore, error) {
	if cacheRoot == "" {
		return nil, errors.New("placestore: cache root is required")
	}
	return &PlaceStore{dir: filepath.Join(cacheRoot, dirName)}, nil
}

// Path returns the file a vault root is stored in. It is exposed so a
// diagnostic or a test can inspect the cache without guessing the hash.
func (s *PlaceStore) Path(root string) string {
	if s == nil || root == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(filepath.Clean(root)))
	return filepath.Join(s.dir, hex.EncodeToString(sum[:])+".json")
}

func (s *PlaceStore) Load(root string) ([]workspaceapp.Position, error) {
	if s == nil || root == "" {
		return nil, errors.New("placestore: vault root is required")
	}
	data, err := os.ReadFile(s.Path(root))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var stored file
	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, err
	}
	if stored.Version != FormatVersion {
		return nil, nil
	}
	if stored.Root != "" && filepath.Clean(stored.Root) != filepath.Clean(root) {
		return nil, nil
	}
	return stored.Entries, nil
}

func (s *PlaceStore) Save(root string, places []workspaceapp.Position) error {
	if s == nil || root == "" {
		return errors.New("placestore: vault root is required")
	}
	if len(places) > workspaceapp.MaxPlaceEntries {
		places = places[:workspaceapp.MaxPlaceEntries]
	}
	entries := make([]workspaceapp.Position, len(places))
	copy(entries, places)
	data, err := json.MarshalIndent(file{
		Version: FormatVersion,
		Root:    filepath.Clean(root),
		Entries: entries,
	}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	_, err = WriteAtomic(s.Path(root), ".places-*.tmp", data, 0o600)
	return err
}

// Exists reports whether a stored path is still a regular file. A directory
// or a deleted note is not a place anything can open.
func (s *PlaceStore) Exists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
