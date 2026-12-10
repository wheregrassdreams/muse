package images

import (
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

type countingLocalFiles struct {
	stat, eval, read atomic.Int64
}

func (c *countingLocalFiles) Stat(path string) (fs.FileInfo, error) {
	c.stat.Add(1)
	return os.Stat(path)
}
func (c *countingLocalFiles) ReadFile(path string) ([]byte, error) {
	c.read.Add(1)
	return os.ReadFile(path)
}
func (c *countingLocalFiles) EvalSymlinks(path string) (string, error) {
	c.eval.Add(1)
	return filepath.EvalSymlinks(path)
}

// TestResolveSourceCachesMetadataForOnePort: a layout asks for the same
// picture's path and identity again and again. On a network mount every one of
// those calls is a round trip, so a repeated resolve must not reach the port.
func TestResolveSourceCachesMetadataForOnePort(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(path, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := &countingLocalFiles{}
	options := SourceOptions{BaseDir: dir, Root: dir, LocalFiles: files}
	if got := ResolveSource("photo.png", options); got != path {
		t.Fatalf("resolve = %q, want %q", got, path)
	}
	statCalls, evalCalls := files.stat.Load(), files.eval.Load()
	if statCalls == 0 || evalCalls == 0 {
		t.Fatalf("first resolve did not reach the port: stat=%d eval=%d", statCalls, evalCalls)
	}
	before := LocalIOStats()
	for i := 0; i < 5; i++ {
		if got := ResolveSource("photo.png", options); got != path {
			t.Fatalf("repeat resolve = %q, want %q", got, path)
		}
	}
	if got := files.stat.Load(); got != statCalls {
		t.Fatalf("repeated resolves reached Stat %d more times", got-statCalls)
	}
	if got := files.eval.Load(); got != evalCalls {
		t.Fatalf("repeated resolves reached EvalSymlinks %d more times", got-evalCalls)
	}
	after := LocalIOStats()
	if after.StatHits <= before.StatHits || after.EvalHits <= before.EvalHits {
		t.Fatalf("cache hits were not counted: before=%+v after=%+v", before, after)
	}
}

// TestInvalidateLocalMetadataForgetsTheAnswers: a watcher refresh must make a
// replaced picture visible without waiting for the cache's TTL.
func TestInvalidateLocalMetadataForgetsTheAnswers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(path, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := &countingLocalFiles{}
	options := SourceOptions{BaseDir: dir, Root: dir, LocalFiles: files}
	ResolveSource("photo.png", options)
	before := files.stat.Load()
	InvalidateLocalMetadata()
	ResolveSource("photo.png", options)
	if got := files.stat.Load(); got <= before {
		t.Fatal("resolving after invalidation was served from the cache")
	}
}

// TestValueLocalFilesAreNeverCached: test doubles and value implementations
// must be asked every time, or a fake's changed answer would be guessed.
func TestValueLocalFilesAreNeverCached(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(path, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	count := &atomic.Int64{}
	files := valueLocalFiles{count: count}
	options := SourceOptions{BaseDir: dir, Root: dir, LocalFiles: files}
	ResolveSource("photo.png", options)
	first := count.Load()
	ResolveSource("photo.png", options)
	if count.Load() <= first {
		t.Fatal("a value LocalFiles was cached")
	}
}

type valueLocalFiles struct{ count *atomic.Int64 }

func (v valueLocalFiles) Stat(path string) (fs.FileInfo, error) {
	v.count.Add(1)
	return os.Stat(path)
}
func (valueLocalFiles) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }
func (valueLocalFiles) EvalSymlinks(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
