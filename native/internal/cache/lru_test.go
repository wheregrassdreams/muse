package cache

import "testing"

func TestTheCacheForgetsTheOldestKeyFirst(t *testing.T) {
	c := New[string, int](2)
	c.Put("a", 1)
	c.Put("b", 2)
	if got, ok := c.Get("a"); !ok || got != 1 {
		t.Fatalf("a = %d, %v", got, ok)
	}
	c.Put("c", 3) // a was just used, so b is the oldest
	if _, ok := c.Get("b"); ok {
		t.Fatalf("b survived; the oldest key must go")
	}
	if got, ok := c.Get("a"); !ok || got != 1 {
		t.Fatalf("a = %d, %v: a was touched and must survive", got, ok)
	}
	if got, ok := c.Get("c"); !ok || got != 3 {
		t.Fatalf("c = %d, %v", got, ok)
	}
}

func TestPutOnAnExistingKeyUpdatesAndKeepsOneSlot(t *testing.T) {
	c := New[string, int](2)
	c.Put("a", 1)
	c.Put("a", 2)
	if c.Len() != 1 {
		t.Fatalf("len = %d, want one slot", c.Len())
	}
	if got, _ := c.Get("a"); got != 2 {
		t.Fatalf("a = %d, want the updated 2", got)
	}
}

func TestDeleteLenAndClear(t *testing.T) {
	c := New[string, int](4)
	c.Put("a", 1)
	c.Put("b", 2)
	if !c.Delete("a") || c.Delete("a") {
		t.Fatal("delete must report the first removal only")
	}
	if c.Len() != 1 {
		t.Fatalf("len = %d, want 1", c.Len())
	}
	c.Clear()
	if c.Len() != 0 {
		t.Fatalf("len after clear = %d", c.Len())
	}
	if _, ok := c.Get("b"); ok {
		t.Fatal("clear kept a key")
	}
}

func TestAZeroLimitCacheKeepsNothing(t *testing.T) {
	c := New[string, int](0)
	c.Put("a", 1)
	if _, ok := c.Get("a"); ok || c.Len() != 0 {
		t.Fatal("a zero-limit cache must keep nothing")
	}
}

func TestANilCacheIsAMiss(t *testing.T) {
	var c *LRU[string, int]
	c.Put("a", 1)
	if _, ok := c.Get("a"); ok || c.Len() != 0 || c.Delete("a") {
		t.Fatal("a nil cache must answer as empty")
	}
	c.Clear()
}
