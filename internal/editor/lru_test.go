package editor

import "testing"

func TestLRUCacheEvictsOldestAndIsNilSafe(t *testing.T) {
	c := newLRU[string, int](2)
	c.Put("a", 1)
	c.Put("b", 2)
	if got, ok := c.Get("a"); !ok || got != 1 {
		t.Fatalf("a = %d, %v", got, ok)
	}
	c.Put("c", 3)
	if _, ok := c.Get("b"); ok {
		t.Fatal("oldest key survived eviction")
	}
	if got, ok := c.Get("a"); !ok || got != 1 {
		t.Fatalf("recent key = %d, %v", got, ok)
	}
	if got, ok := c.Get("c"); !ok || got != 3 {
		t.Fatalf("new key = %d, %v", got, ok)
	}
	var nilCache *lruCache[string, int]
	nilCache.Put("x", 1)
	if _, ok := nilCache.Get("x"); ok || nilCache.Len() != 0 || nilCache.Delete("x") {
		t.Fatal("nil cache must be empty")
	}
	if c := newLRU[string, int](0); func() bool { c.Put("a", 1); return c.Len() != 0 }() {
		t.Fatal("zero-limit cache kept a key")
	}
}
