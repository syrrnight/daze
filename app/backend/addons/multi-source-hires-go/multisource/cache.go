package multisource

import (
	"container/list"
	"sync"
	"time"
)

type cacheEntry[V any] struct {
	key string
	value V
	expires time.Time
}

// Cache is a bounded, concurrency-safe TTL cache with least-recently-used eviction.
type Cache[V any] struct {
	mu sync.Mutex
	ttl time.Duration
	capacity int
	items map[string]*list.Element
	order *list.List
}

func NewCache[V any](ttl time.Duration, capacity int) *Cache[V] {
	if capacity < 1 { capacity = 1 }
	return &Cache[V]{ttl: ttl, capacity: capacity, items: make(map[string]*list.Element), order: list.New()}
}

func (c *Cache[V]) Get(key string) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var zero V
	element, ok := c.items[key]
	if !ok { return zero, false }
	entry := element.Value.(*cacheEntry[V])
	if !entry.expires.IsZero() && time.Now().After(entry.expires) {
		c.remove(element)
		return zero, false
	}
	c.order.MoveToFront(element)
	return entry.value, true
}

func (c *Cache[V]) Set(key string, value V) V {
	c.mu.Lock()
	defer c.mu.Unlock()
	if element, ok := c.items[key]; ok {
		entry := element.Value.(*cacheEntry[V])
		entry.value = value
		entry.expires = c.expiry()
		c.order.MoveToFront(element)
		return value
	}
	for len(c.items) >= c.capacity { c.remove(c.order.Back()) }
	entry := &cacheEntry[V]{key:key, value:value, expires:c.expiry()}
	c.items[key] = c.order.PushFront(entry)
	return value
}

func (c *Cache[V]) Size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items)
}

func (c *Cache[V]) expiry() time.Time {
	if c.ttl <= 0 { return time.Time{} }
	return time.Now().Add(c.ttl)
}

func (c *Cache[V]) remove(element *list.Element) {
	if element == nil { return }
	entry := element.Value.(*cacheEntry[V])
	delete(c.items, entry.key)
	c.order.Remove(element)
}
