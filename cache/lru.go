// Package cache holds the app's one bounded, least-recently-used map. The
// algorithm is the same whatever the value type is; the policy around it — a
// time to live, a key that must never be kept, a cleared-by-the-watcher
// shortcut — stays with the caller.
package cache

import "container/list"

// LRU is a bounded map that forgets the least recently used key first.
//
// It is not safe for concurrent use. A cache shared between goroutines keeps
// its own mutex around it (the image metadata cache does); a cache that lives
// on one goroutine — the editor's measured heights — pays nothing for a lock
// it does not need.
type LRU[K comparable, V any] struct {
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
func New[K comparable, V any](limit int) *LRU[K, V] {
	if limit < 0 {
		limit = 0
	}
	return &LRU[K, V]{limit: limit, items: make(map[K]*item[K, V])}
}

// Get returns the value under key and marks it as the most recently used.
func (c *LRU[K, V]) Get(key K) (V, bool) {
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
func (c *LRU[K, V]) Put(key K, v V) {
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
func (c *LRU[K, V]) Delete(key K) bool {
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
func (c *LRU[K, V]) Len() int {
	if c == nil {
		return 0
	}
	return len(c.items)
}

// Clear forgets every key.
func (c *LRU[K, V]) Clear() {
	if c == nil {
		return
	}
	c.items = make(map[K]*item[K, V])
	c.order.Init()
}
