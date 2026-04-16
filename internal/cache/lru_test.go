package cache

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestCache_SetAndGet(t *testing.T) {
	c := New(100, 0)
	c.Set("foo", []byte("bar"), 0)
	v, ok := c.Get("foo")
	if !ok {
		t.Fatal("expected hit")
	}
	if string(v) != "bar" {
		t.Errorf("got %q, want %q", v, "bar")
	}
}

func TestCache_Miss(t *testing.T) {
	c := New(100, 0)
	_, ok := c.Get("nonexistent")
	if ok {
		t.Error("expected miss")
	}
}

func TestCache_TTL_Expiry(t *testing.T) {
	c := New(100, 0)
	c.Set("ttl-key", []byte("value"), 10*time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	_, ok := c.Get("ttl-key")
	if ok {
		t.Error("expected expired entry to be a miss")
	}
}

func TestCache_TTL_NoExpiry(t *testing.T) {
	c := New(100, 0)
	c.Set("persist", []byte("data"), 0)
	time.Sleep(10 * time.Millisecond)
	_, ok := c.Get("persist")
	if !ok {
		t.Error("expected non-expiring entry to still be present")
	}
}

func TestCache_LRU_Eviction(t *testing.T) {
	c := New(3, 0)
	c.Set("a", []byte("1"), 0)
	c.Set("b", []byte("2"), 0)
	c.Set("c", []byte("3"), 0)

	// Access "a" to make it recently used
	c.Get("a")

	// Insert new entry — should evict "b" (LRU)
	c.Set("d", []byte("4"), 0)

	if _, ok := c.Get("b"); ok {
		t.Error("expected 'b' to be evicted")
	}
	if _, ok := c.Get("a"); !ok {
		t.Error("expected 'a' to still be present")
	}
	if _, ok := c.Get("c"); !ok {
		t.Error("expected 'c' to still be present")
	}
	if _, ok := c.Get("d"); !ok {
		t.Error("expected 'd' to be present")
	}
}

func TestCache_Update(t *testing.T) {
	c := New(10, 0)
	c.Set("key", []byte("v1"), 0)
	c.Set("key", []byte("v2"), 0)
	v, ok := c.Get("key")
	if !ok {
		t.Fatal("expected hit after update")
	}
	if string(v) != "v2" {
		t.Errorf("got %q, want %q", v, "v2")
	}
}

func TestCache_Delete(t *testing.T) {
	c := New(10, 0)
	c.Set("del", []byte("val"), 0)
	c.Delete("del")
	if _, ok := c.Get("del"); ok {
		t.Error("expected deleted entry to be missing")
	}
}

func TestCache_Flush(t *testing.T) {
	c := New(10, 0)
	for i := 0; i < 5; i++ {
		c.Set(fmt.Sprintf("k%d", i), []byte("v"), 0)
	}
	c.Flush()
	stats := c.Stats()
	if stats.Size != 0 {
		t.Errorf("expected size 0 after flush, got %d", stats.Size)
	}
}

func TestCache_Stats(t *testing.T) {
	c := New(10, 0)
	c.Set("x", []byte("1"), 0)
	c.Get("x")        // hit
	c.Get("missing")  // miss

	s := c.Stats()
	if s.Hits != 1 {
		t.Errorf("expected 1 hit, got %d", s.Hits)
	}
	if s.Misses != 1 {
		t.Errorf("expected 1 miss, got %d", s.Misses)
	}
	if s.Size != 1 {
		t.Errorf("expected size 1, got %d", s.Size)
	}
	if s.Capacity != 10 {
		t.Errorf("expected capacity 10, got %d", s.Capacity)
	}
}

func TestCache_HitRate(t *testing.T) {
	c := New(10, 0)
	c.Set("h", []byte("v"), 0)
	for i := 0; i < 3; i++ {
		c.Get("h") // 3 hits
	}
	c.Get("m") // 1 miss
	rate := c.HitRate()
	if rate != 0.75 {
		t.Errorf("expected hit rate 0.75, got %f", rate)
	}
}

func TestCache_Concurrent(t *testing.T) {
	c := New(1000, 0)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			key := fmt.Sprintf("key-%d", i)
			c.Set(key, []byte("value"), 100*time.Millisecond)
			c.Get(key)
			c.Delete(key)
		}(i)
	}
	wg.Wait()
}

func TestCache_ValueIsolation(t *testing.T) {
	c := New(10, 0)
	original := []byte("hello")
	c.Set("iso", original, 0)

	// mutate original
	original[0] = 'X'

	v, ok := c.Get("iso")
	if !ok {
		t.Fatal("expected hit")
	}
	if v[0] == 'X' {
		t.Error("cache value should be isolated from original slice")
	}
}
