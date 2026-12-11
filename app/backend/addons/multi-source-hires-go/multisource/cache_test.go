package multisource

import (
	"testing"
	"time"
)

func TestCacheEvictsLeastRecentlyUsed(t *testing.T) {
	c := NewCache[string](time.Minute, 2)
	c.Set("a", "A")
	c.Set("b", "B")
	if _, ok := c.Get("a"); !ok { t.Fatal("missing a") }
	c.Set("c", "C")
	if _, ok := c.Get("b"); ok { t.Fatal("expected b to be evicted") }
	if v, ok := c.Get("a"); !ok || v != "A" { t.Fatal("recently used entry was evicted") }
}

func TestCacheExpires(t *testing.T) {
	c := NewCache[int](time.Millisecond, 2)
	c.Set("x", 7)
	time.Sleep(5*time.Millisecond)
	if _, ok := c.Get("x"); ok { t.Fatal("expected entry to expire") }
}
