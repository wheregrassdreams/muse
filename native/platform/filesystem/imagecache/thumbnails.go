package imagecache

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"muse/platform/filesystem/atomicfile"
)

const (
	// ThumbnailDirName is the cache namespace for encoded thumbnail blobs. It
	// is a sibling of the remote image cache's "images" directory so the two
	// can be swept independently: a remote source image is tens to hundreds of
	// KB, a thumbnail is one to a few KB.
	ThumbnailDirName = "thumbs"
	// DefaultThumbnailQuota bounds the thumbnail namespace. At ~1-2 KB per
	// 28-64 px blob, 32 MiB holds tens of thousands of pictures, far more than
	// a vault needs, while still capping a pathological cache.
	DefaultThumbnailQuota int64 = 32 << 20
	// maxThumbnailBlobBytes mirrors the component's read bound. A blob above
	// it is corrupt or legacy, not a thumbnail; treating it as absent keeps a
	// bad file from being loaded or counted against the quota.
	maxThumbnailBlobBytes = 512 << 10
)

// ThumbnailStore persists encoded thumbnail blobs under <cacheRoot>/thumbs.
// Keys are the component's 64-hex SHA-256 digests, so a filename never
// contains a source path. Files are written atomically with 0600 in a 0700
// directory and the whole namespace is kept under an LRU quota.
//
// The zero value is not usable; NewThumbnailStore always returns a non-nil
// store. A store without a cache root, or one whose directory cannot be
// created (read-only cache home, a file in the way), reports errors from Read
// and Write; the thumbnail component treats that as a cache miss and falls
// back to decoding the source, so a broken cache never breaks thumbnails.
type ThumbnailStore struct {
	dir      string
	maxBytes int64

	mu      sync.Mutex
	ready   bool
	initErr error
	sizes   map[string]int64
	total   int64
}

// NewThumbnailStore creates the thumbnail namespace beneath cacheRoot. A
// maxBytes of zero or less uses DefaultThumbnailQuota. An empty cache root
// disables disk IO but still returns a useful error-reporting store.
func NewThumbnailStore(cacheRoot string, maxBytes int64) *ThumbnailStore {
	if maxBytes <= 0 {
		maxBytes = DefaultThumbnailQuota
	}
	s := &ThumbnailStore{maxBytes: maxBytes, sizes: make(map[string]int64)}
	if cacheRoot != "" {
		s.dir = filepath.Join(cacheRoot, ThumbnailDirName)
	}
	return s
}

func (s *ThumbnailStore) validateKey(key string) error {
	if s == nil {
		return errors.New("imagecache: thumbnail store is nil")
	}
	if !validKey.MatchString(key) {
		return errors.New("imagecache: invalid thumbnail cache key")
	}
	return nil
}

// initLocked creates the directory and scans existing blobs once, sweeping
// them to the quota. The scan is lazy, on the first read or write, so opening
// the app does not stat a cold cache on the UI thread. A failed initialization
// is remembered: subsequent operations fail fast and the thumbnail component
// stays on its in-memory path.
func (s *ThumbnailStore) initLocked() error {
	if s.ready {
		return s.initErr
	}
	s.ready = true
	if s.dir == "" {
		s.initErr = errors.New("imagecache: thumbnail cache root is empty")
		return s.initErr
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		s.initErr = fmt.Errorf("imagecache: create thumbnail directory: %w", err)
		return s.initErr
	}
	if err := s.scanLocked(); err != nil {
		s.initErr = err
		return err
	}
	s.evictLocked("")
	return nil
}

func (s *ThumbnailStore) scanLocked() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return fmt.Errorf("imagecache: list thumbnail directory: %w", err)
	}
	clear(s.sizes)
	s.total = 0
	for _, entry := range entries {
		if entry.IsDir() || !validKey.MatchString(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.Size() <= 0 || info.Size() > maxThumbnailBlobBytes {
			_ = os.Remove(filepath.Join(s.dir, entry.Name()))
			continue
		}
		s.sizes[entry.Name()] = info.Size()
		s.total += info.Size()
	}
	return nil
}

// Read returns one encoded blob and marks it recently used. Touching the file
// mtime is the on-disk LRU signal that survives a restart; it runs on the
// thumbnail decode worker, once per cold memory entry, never per frame.
func (s *ThumbnailStore) Read(key string) ([]byte, error) {
	if err := s.validateKey(key); err != nil {
		return nil, err
	}
	s.mu.Lock()
	err := s.initLocked()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(s.dir, key)
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() <= 0 || info.Size() > maxThumbnailBlobBytes {
		_ = s.Delete(key)
		return nil, errors.New("imagecache: thumbnail blob has invalid size")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	return data, nil
}

// Write replaces one blob atomically, then sweeps the namespace if the write
// crossed the quota. The mutex covers the accounting; concurrent workers can
// write different keys without corrupting the total.
func (s *ThumbnailStore) Write(key string, data []byte) error {
	if err := s.validateKey(key); err != nil {
		return err
	}
	if len(data) == 0 || len(data) > maxThumbnailBlobBytes {
		return errors.New("imagecache: thumbnail blob has invalid size")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.initLocked(); err != nil {
		return err
	}
	if _, err := atomicfile.Write(filepath.Join(s.dir, key), ".thumb-*.tmp", data, 0o600); err != nil {
		return fmt.Errorf("imagecache: write thumbnail: %w", err)
	}
	old := s.sizes[key]
	s.sizes[key] = int64(len(data))
	s.total += int64(len(data)) - old
	s.evictLocked(key)
	return nil
}

// Delete removes one blob. A missing file is already the wanted state.
func (s *ThumbnailStore) Delete(key string) error {
	if err := s.validateKey(key); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.initLocked(); err != nil {
		return err
	}
	err := os.Remove(filepath.Join(s.dir, key))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	s.total -= s.sizes[key]
	delete(s.sizes, key)
	return nil
}

// Sweep applies the quota now. The store already sweeps after a write and on
// first use; this is for an explicit maintenance call and for tests.
func (s *ThumbnailStore) Sweep() error {
	if s == nil {
		return errors.New("imagecache: thumbnail store is nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.initLocked(); err != nil {
		return err
	}
	if err := s.scanLocked(); err != nil {
		return err
	}
	s.evictLocked("")
	return nil
}

// evictLocked drops the oldest-written blobs until the quota holds. keep is
// the blob just written; it is spared so a single entry larger than a tiny
// test quota still persists instead of being deleted immediately. The disk
// LRU uses file mtime because that survives a restart; Read touches it.
func (s *ThumbnailStore) evictLocked(keep string) {
	if s.total <= s.maxBytes {
		return
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	type victim struct {
		name string
		mod  time.Time
		size int64
	}
	victims := make([]victim, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !validKey.MatchString(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		victims = append(victims, victim{name: entry.Name(), mod: info.ModTime(), size: info.Size()})
	}
	sort.Slice(victims, func(i, j int) bool {
		if !victims[i].mod.Equal(victims[j].mod) {
			return victims[i].mod.Before(victims[j].mod)
		}
		return victims[i].name < victims[j].name
	})
	for _, v := range victims {
		if s.total <= s.maxBytes {
			break
		}
		if v.name == keep {
			continue
		}
		if err := os.Remove(filepath.Join(s.dir, v.name)); err != nil {
			continue
		}
		if size, ok := s.sizes[v.name]; ok {
			s.total -= size
			delete(s.sizes, v.name)
		} else {
			s.total -= v.size
		}
	}
}
