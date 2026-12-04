package images

import (
	"container/list"
	"io/fs"
	"reflect"
	"sync"
	"sync/atomic"
	"time"
)

// A vault on another filesystem, such as Windows reading a WSL path over the
// 9p share, answers Stat and EvalSymlinks in milliseconds instead of
// microseconds. The layout asks for a picture's resolved path and identity
// many times (per placement, per rebuild), so the resolver remembers those
// answers for a short time. The cache is keyed by the LocalFiles instance: a
// concrete pointer is cached, a value type (almost always a test double) is
// not, so a fake that changes its answers is never second-guessed.
const (
	// The vault watcher calls InvalidateLocalMetadata when files change, so the
	// TTL only bounds a missed event. Long enough that a page opened again does
	// not pay the mount's round trips for paths that did not move.
	symlinkCacheTTL = 5 * time.Minute
	statCacheTTL    = 2 * time.Second
	ioCacheLimit    = 4096
)

type ioCacheKey struct {
	files uintptr
	path  string
}

type ioCacheEntry struct {
	key      ioCacheKey
	resolved string
	info     fs.FileInfo
	at       time.Time
	elem     *list.Element
}

type ioCache struct {
	mu      sync.Mutex
	entries map[ioCacheKey]*ioCacheEntry
	lru     list.List
}

var symlinkCache = ioCache{entries: make(map[ioCacheKey]*ioCacheEntry)}
var statCache = ioCache{entries: make(map[ioCacheKey]*ioCacheEntry)}

// cacheIdentity is the LocalFiles pointer whose answers the cache may keep.
// A value implementation returns 0: it is not safe to identify it, and test
// doubles must always be asked.
func cacheIdentity(files LocalFiles) uintptr {
	v := reflect.ValueOf(files)
	if v.IsValid() && v.Kind() == reflect.Ptr && !v.IsNil() {
		return v.Pointer()
	}
	return 0
}

func (c *ioCache) lookup(key ioCacheKey, now time.Time, ttl time.Duration) (*ioCacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[key]
	if e == nil {
		return nil, false
	}
	if now.Sub(e.at) > ttl {
		c.removeLocked(e)
		return nil, false
	}
	c.lru.MoveToFront(e.elem)
	return e, true
}

func (c *ioCache) store(key ioCacheKey, e *ioCacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if old := c.entries[key]; old != nil {
		c.lru.Remove(old.elem)
	}
	e.key = key
	e.elem = c.lru.PushFront(key)
	c.entries[key] = e
	for c.lru.Len() > ioCacheLimit {
		back := c.lru.Back()
		if back == nil {
			break
		}
		k := back.Value.(ioCacheKey)
		if old := c.entries[k]; old != nil {
			c.lru.Remove(old.elem)
			delete(c.entries, k)
		}
	}
}

func (c *ioCache) removeLocked(e *ioCacheEntry) {
	c.lru.Remove(e.elem)
	delete(c.entries, e.key)
}

// localIO counts the calls that actually reached the filesystem and the time
// they took. The diagnostics log reports them, so a slow vault mount can be
// told from slow decoding.
var localIO struct {
	stats, statHits, evals, evalHits atomic.Int64
	reads, readNanos                 atomic.Int64
	statNanos, evalNanos             atomic.Int64
}

// InvalidateLocalMetadata drops the short-lived Stat and EvalSymlinks answers.
// The vault watcher calls it when files change, so an edited picture is read
// and decoded again instead of being served from the metadata cache.
func InvalidateLocalMetadata() {
	for _, c := range []*ioCache{&symlinkCache, &statCache} {
		c.mu.Lock()
		clear(c.entries)
		c.lru.Init()
		c.mu.Unlock()
	}
}

// LocalIOCounters reports the calls this process made to the local filesystem
// port for image metadata, and how many of them the short caches answered.
type LocalIOCounters struct {
	Stats, StatHits int64
	Evals, EvalHits int64
	Reads           int64
	StatTime        time.Duration
	EvalTime        time.Duration
	ReadTime        time.Duration
}

func LocalIOStats() LocalIOCounters {
	return LocalIOCounters{
		Stats: localIO.stats.Load(), StatHits: localIO.statHits.Load(),
		Evals: localIO.evals.Load(), EvalHits: localIO.evalHits.Load(),
		Reads:    localIO.reads.Load(),
		StatTime: time.Duration(localIO.statNanos.Load()),
		EvalTime: time.Duration(localIO.evalNanos.Load()),
		ReadTime: time.Duration(localIO.readNanos.Load()),
	}
}

// statLocal stats a path through the short cache, when the port can be
// identified. Errors are not cached: a file that appears must be seen.
func statLocal(files LocalFiles, path string) (fs.FileInfo, error) {
	if files == nil {
		return nil, ErrLocalFilesRequired
	}
	key := ioCacheKey{files: cacheIdentity(files), path: path}
	if key.files != 0 {
		if e, ok := statCache.lookup(key, time.Now(), statCacheTTL); ok {
			localIO.statHits.Add(1)
			return e.info, nil
		}
	}
	start := time.Now()
	info, err := files.Stat(path)
	localIO.stats.Add(1)
	localIO.statNanos.Add(time.Since(start).Nanoseconds())
	if err != nil {
		return nil, err
	}
	if key.files != 0 {
		statCache.store(key, &ioCacheEntry{info: info, at: time.Now()})
	}
	return info, nil
}

// evalSymlinksLocal resolves a path through the symlink cache. Resolution is
// the expensive half of a resolve on a network mount: Go stats each component
// in turn.
func evalSymlinksLocal(files LocalFiles, path string) (string, error) {
	if files == nil {
		return "", ErrLocalFilesRequired
	}
	key := ioCacheKey{files: cacheIdentity(files), path: path}
	if key.files != 0 {
		if e, ok := symlinkCache.lookup(key, time.Now(), symlinkCacheTTL); ok {
			localIO.evalHits.Add(1)
			return e.resolved, nil
		}
	}
	start := time.Now()
	resolved, err := files.EvalSymlinks(path)
	localIO.evals.Add(1)
	localIO.evalNanos.Add(time.Since(start).Nanoseconds())
	if err != nil {
		return "", err
	}
	if key.files != 0 {
		symlinkCache.store(key, &ioCacheEntry{resolved: resolved, at: time.Now()})
	}
	return resolved, nil
}

// readLocal reads an image's bytes and counts the round trip. The encoded-byte
// cache in the loader is what keeps a second display width from paying it.
func readLocal(files LocalFiles, path string) ([]byte, error) {
	if files == nil {
		return nil, ErrLocalFilesRequired
	}
	start := time.Now()
	data, err := files.ReadFile(path)
	localIO.reads.Add(1)
	localIO.readNanos.Add(time.Since(start).Nanoseconds())
	return data, err
}
