package images

import (
	"container/list"
	"sync"
)

// SourceCacheBytes bounds encoded image bytes retained for another display
// width. A page decodes a picture for its column, a card for its box, and a
// thumbnail for its own; without the bytes each width re-reads the file. On a
// network mount (Windows reading a WSL vault) that read is the expensive part,
// while the bytes are tiny next to the decoded pixels.
const SourceCacheBytes = 32 << 20

type sourceCacheKey struct {
	path      string
	mod, size int64
}

type sourceCacheEntry struct {
	key  sourceCacheKey
	data []byte
	elem *list.Element
}

type sourceCache struct {
	mu      sync.Mutex
	max     int64
	bytes   int64
	entries map[sourceCacheKey]*list.Element
	lru     list.List
}

func newSourceCache(max int64) *sourceCache {
	if max <= 0 {
		max = SourceCacheBytes
	}
	return &sourceCache{max: max, entries: make(map[sourceCacheKey]*list.Element)}
}

func (c *sourceCache) get(path string, mod, size int64) ([]byte, bool) {
	if c == nil {
		return nil, false
	}
	key := sourceCacheKey{path: path, mod: mod, size: size}
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[key]
	if e == nil {
		return nil, false
	}
	c.lru.MoveToFront(e)
	return e.Value.(*sourceCacheEntry).data, true
}

func (c *sourceCache) put(path string, mod, size int64, data []byte) {
	if c == nil || len(data) == 0 || int64(len(data)) > c.max {
		return
	}
	key := sourceCacheKey{path: path, mod: mod, size: size}
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.entries[key]; e != nil {
		c.lru.MoveToFront(e)
		return
	}
	e := c.lru.PushFront(&sourceCacheEntry{key: key, data: data})
	c.entries[key] = e
	c.bytes += int64(len(data))
	for c.bytes > c.max {
		back := c.lru.Back()
		if back == nil {
			break
		}
		victim := back.Value.(*sourceCacheEntry)
		c.lru.Remove(back)
		delete(c.entries, victim.key)
		c.bytes -= int64(len(victim.data))
	}
}

// Stats reports entries and encoded bytes retained for other display widths.
func (c *sourceCache) Stats() (entries int, bytes int64) {
	if c == nil {
		return 0, 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lru.Len(), c.bytes
}
