// Package cache implements a thread-safe, in-memory LRU cache with optional
// per-entry TTL expiry and Prometheus-compatible hit/miss metrics.
package cache

import (
	"container/list"
	"sync"
	"time"
)

// item is stored in the cache map and doubly-linked list.
type item struct {
	key       string
	value     []byte
	expiresAt time.Time
	element   *list.Element
}

// expired reports whether this item has passed its TTL.
func (it *item) expired() bool {
	return !it.expiresAt.IsZero() && time.Now().After(it.expiresAt)
}

// Stats holds point-in-time cache performance counters.
type Stats struct {
	Hits      uint64
	Misses    uint64
	Evictions uint64
	Size      int
	Capacity  int
}

// Cache is a bounded LRU cache with optional per-key TTL.
type Cache struct {
	mu        sync.Mutex
	capacity  int
	items     map[string]*item
	order     *list.List // front = most-recently used
	hits      uint64
	misses    uint64
	evictions uint64
	stopCh    chan struct{}
}

// New creates a Cache with the given capacity. If sweepInterval > 0,
// a background goroutine runs to eagerly evict expired entries.
func New(capacity int, sweepInterval time.Duration) *Cache {
	c := &Cache{
		capacity: capacity,
		items:    make(map[string]*item, capacity),
		order:    list.New(),
		stopCh:   make(chan struct{}),
	}
	if sweepInterval > 0 {
		go c.sweep(sweepInterval)
	}
	return c
}

// Set stores the value under key. If ttl > 0, the entry expires after ttl.
// If the cache is at capacity, the least-recently-used entry is evicted first.
func (c *Cache) Set(key string, value []byte, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if it, ok := c.items[key]; ok {
		c.order.MoveToFront(it.element)
		it.value = value
		if ttl > 0 {
			it.expiresAt = time.Now().Add(ttl)
		} else {
			it.expiresAt = time.Time{}
		}
		return
	}

	if c.order.Len() >= c.capacity {
		c.evictLRU()
	}

	it := &item{key: key, value: value}
	if ttl > 0 {
		it.expiresAt = time.Now().Add(ttl)
	}
	it.element = c.order.PushFront(it)
	c.items[key] = it
}

// Get retrieves the value for key. Returns nil and false on cache miss or expiry.
func (c *Cache) Get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	it, ok := c.items[key]
	if !ok {
		c.misses++
		return nil, false
	}
	if it.expired() {
		c.removeItem(it)
		c.misses++
		return nil, false
	}
	c.order.MoveToFront(it.element)
	c.hits++

	out := make([]byte, len(it.value))
	copy(out, it.value)
	return out, true
}

// Delete removes a key from the cache. No-op if key is not present.
func (c *Cache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if it, ok := c.items[key]; ok {
		c.removeItem(it)
	}
}

// Flush removes all entries from the cache.
func (c *Cache) Flush() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = make(map[string]*item, c.capacity)
	c.order.Init()
}

// Stats returns a point-in-time snapshot of cache metrics.
func (c *Cache) Stats() Stats {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Stats{
		Hits:      c.hits,
		Misses:    c.misses,
		Evictions: c.evictions,
		Size:      c.order.Len(),
		Capacity:  c.capacity,
	}
}

// HitRate returns the cache hit rate as a float in [0, 1].
func (c *Cache) HitRate() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	total := c.hits + c.misses
	if total == 0 {
		return 0
	}
	return float64(c.hits) / float64(total)
}

// Close stops the background sweep goroutine.
func (c *Cache) Close() {
	close(c.stopCh)
}

func (c *Cache) evictLRU() {
	oldest := c.order.Back()
	if oldest != nil {
		c.removeItem(oldest.Value.(*item))
		c.evictions++
	}
}

func (c *Cache) removeItem(it *item) {
	c.order.Remove(it.element)
	delete(c.items, it.key)
}

func (c *Cache) sweep(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-c.stopCh:
			return
		case <-ticker.C:
			c.mu.Lock()
			for _, it := range c.items {
				if it.expired() {
					c.removeItem(it)
				}
			}
			c.mu.Unlock()
		}
	}
}
