// Package recentstore persists recently opened workspace paths as JSON.
package platform

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	workspaceapp "github.com/wheregrassdreams/tarn/internal/core/workspace"
)

type RecentStore struct{ path string }

var _ workspaceapp.RecentRepository = (*RecentStore)(nil)

func NewRecentStore(path string) *RecentStore { return &RecentStore{path: path} }

func DefaultRecentStorePath() string {
	if dir := os.Getenv("TARN_CONFIG_DIR"); dir != "" {
		return filepath.Join(dir, "recent.json")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "Muse", "recent.json")
}

func (s *RecentStore) Load() ([]workspaceapp.RecentEntry, error) {
	if s == nil || s.path == "" {
		return nil, errors.New("recent store path is empty")
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []workspaceapp.RecentEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func (s *RecentStore) Save(entries []workspaceapp.RecentEntry) error {
	if s == nil || s.path == "" {
		return errors.New("recent store path is empty")
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	_, err = WriteAtomic(s.path, ".recent-*.tmp", data, 0o600)
	return err
}

func (s *RecentStore) Exists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info != nil
}
