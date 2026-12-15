// The editor's bounded, least-recently-used map. It is a local copy of the
// same small algorithm the app cache provides, kept here so the editor core
// does not import the app cache package.
package editor

import "container/list"

// LRU is a bounded map that forgets the least recently used key first.
//
// It is not safe for concurrent use. A cache shared between goroutines keeps
// its own mutex around it (the image metadata cache does); a cache that lives
// on one goroutine — the editor's measured heights — pays nothing for a lock
// it does not need.
type lruCache[K comparable, V any] struct {
	limit int
	order list.List // front is the most recently used
	items map[K]*item[K, V]
}

type item[K comparable, V any] struct {
	val  V
	elem *list.Element
}

// New returns a cache that keeps at most limit keys. A limit of zero or less
// keeps nothing, and every method on a nil cache is a miss.
func newLRU[K comparable, V any](limit int) *lruCache[K, V] {
	if limit < 0 {
		limit = 0
	}
	return &lruCache[K, V]{limit: limit, items: make(map[K]*item[K, V])}
}

// Get returns the value under key and marks it as the most recently used.
func (c *lruCache[K, V]) Get(key K) (V, bool) {
	var zero V
	if c == nil || c.limit <= 0 {
		return zero, false
	}
	it, ok := c.items[key]
	if !ok {
		return zero, false
	}
	c.order.MoveToFront(it.elem)
	return it.val, true
}

// Put stores v under key as the most recently used, evicting the oldest key
// when the cache is already full.
func (c *lruCache[K, V]) Put(key K, v V) {
	if c == nil || c.limit <= 0 {
		return
	}
	if it, ok := c.items[key]; ok {
		it.val = v
		c.order.MoveToFront(it.elem)
		return
	}
	c.items[key] = &item[K, V]{val: v, elem: c.order.PushFront(key)}
	for c.order.Len() > c.limit {
		back := c.order.Back()
		if back == nil {
			break
		}
		evicted, _ := back.Value.(K)
		c.order.Remove(back)
		delete(c.items, evicted)
	}
}

// Delete forgets key, reporting whether it was there.
func (c *lruCache[K, V]) Delete(key K) bool {
	if c == nil {
		return false
	}
	it, ok := c.items[key]
	if !ok {
		return false
	}
	c.order.Remove(it.elem)
	delete(c.items, key)
	return true
}

// Len reports how many keys the cache holds.
func (c *lruCache[K, V]) Len() int {
	if c == nil {
		return 0
	}
	return len(c.items)
}

// Clear forgets every key.
func (c *lruCache[K, V]) Clear() {
	if c == nil {
		return
	}
	c.items = make(map[K]*item[K, V])
	c.order.Init()
}
