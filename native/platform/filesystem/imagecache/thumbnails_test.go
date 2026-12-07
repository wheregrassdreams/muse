package imagecache

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestThumbnailStorePersistsAcrossInstancesAndSweepsQuota(t *testing.T) {
	root := t.TempDir()
	first := NewThumbnailStore(root, 250)
	keys := []string{strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)}
	payload := bytes.Repeat([]byte{0x7f}, 100)
	for _, key := range keys[:2] {
		if err := first.Write(key, payload); err != nil {
			t.Fatal(err)
		}
	}
	// Make the first blob the oldest so the quota sweep has a deterministic
	// victim; Write itself stamps the second one now.
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(root, ThumbnailDirName, keys[0]), old, old); err != nil {
		t.Fatal(err)
	}

	second := NewThumbnailStore(root, 250)
	for _, key := range keys[:2] {
		got, err := second.Read(key)
		if err != nil || !bytes.Equal(got, payload) {
			t.Fatalf("cross-instance read %s = %d bytes, %v", key, len(got), err)
		}
	}
	// Read touches the LRU stamp, so restore the ordering before the write
	// that crosses the quota.
	if err := os.Chtimes(filepath.Join(root, ThumbnailDirName, keys[0]), old, old); err != nil {
		t.Fatal(err)
	}
	if err := second.Write(keys[2], payload); err != nil {
		t.Fatal(err)
	}
	if _, err := second.Read(keys[0]); !os.IsNotExist(err) {
		t.Fatalf("oldest blob still readable after quota sweep: %v", err)
	}
	for _, key := range keys[1:] {
		if _, err := second.Read(key); err != nil {
			t.Fatalf("newer blob %s missing after sweep: %v", key, err)
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, ThumbnailDirName))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !validKey.MatchString(entry.Name()) || strings.Contains(entry.Name(), string(filepath.Separator)) {
			t.Fatalf("cache filename %q is not an opaque hash", entry.Name())
		}
		info, err := entry.Info()
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("cache file %s mode = %v, want no group/other bits", entry.Name(), info.Mode().Perm())
		}
	}
	info, err := os.Stat(filepath.Join(root, ThumbnailDirName))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("cache directory mode = %v, want 0700", info.Mode().Perm())
	}
}

func TestThumbnailStoreRejectsInvalidKeysAndPaths(t *testing.T) {
	store := NewThumbnailStore(t.TempDir(), 1024)
	for _, key := range []string{"../escape", "not-a-hash", strings.Repeat("A", 64)} {
		if err := store.Write(key, []byte("x")); err == nil {
			t.Fatalf("accepted invalid key %q", key)
		}
	}
	if err := store.Write(strings.Repeat("a", 64), []byte("payload")); err != nil {
		t.Fatal(err)
	}
}

func TestThumbnailStoreUnavailableDirectoryFallsBack(t *testing.T) {
	root := t.TempDir()
	// A regular file where the namespace must be makes MkdirAll fail, which is
	// the portable stand-in for a read-only or otherwise unavailable cache.
	if err := os.WriteFile(filepath.Join(root, ThumbnailDirName), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewThumbnailStore(root, 1024)
	key := strings.Repeat("d", 64)
	if err := store.Write(key, []byte("payload")); err == nil {
		t.Fatal("write into unavailable cache directory succeeded")
	}
	if _, err := store.Read(key); err == nil {
		t.Fatal("read from unavailable cache directory succeeded")
	}
	// A second attempt fails fast instead of retrying the broken directory.
	if err := store.Write(key, []byte("payload")); err == nil {
		t.Fatal("write retried an unavailable cache directory")
	}
}

func TestThumbnailStoreEmptyRootIsDisabled(t *testing.T) {
	store := NewThumbnailStore("", 1024)
	if store == nil {
		t.Fatal("constructor returned nil")
	}
	key := strings.Repeat("e", 64)
	if err := store.Write(key, []byte("payload")); err == nil {
		t.Fatal("empty cache root accepted a write")
	}
	if _, err := store.Read(key); err == nil {
		t.Fatal("empty cache root accepted a read")
	}
}

func TestThumbnailStoreSweepsOnFirstUse(t *testing.T) {
	root := t.TempDir()
	writer := NewThumbnailStore(root, 4096)
	keys := []string{strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)}
	for _, key := range keys {
		if err := writer.Write(key, bytes.Repeat([]byte{1}, 100)); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(root, ThumbnailDirName, keys[0]), old, old); err != nil {
		t.Fatal(err)
	}
	// A new store with a tighter quota sweeps existing blobs on first use,
	// before answering even a miss. Production uses the same path on launch.
	tight := NewThumbnailStore(root, 250)
	if _, err := tight.Read(strings.Repeat("d", 64)); !os.IsNotExist(err) {
		t.Fatalf("missing key read = %v, want not-exist", err)
	}
	if _, err := tight.Read(keys[0]); !os.IsNotExist(err) {
		t.Fatalf("oldest blob survived the startup sweep: %v", err)
	}
	for _, key := range keys[1:] {
		if _, err := tight.Read(key); err != nil {
			t.Fatalf("newer blob %s missing after startup sweep: %v", key, err)
		}
	}
}
