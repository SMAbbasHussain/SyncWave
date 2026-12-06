package cache

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestCache_LRUAndExpirationAndPrefix(t *testing.T) {
	c := New(2, 50*time.Millisecond)
	c.Set("user:1", "alice")
	c.Set("user:2", "bob")

	// Access user:1 so user:2 becomes LRU.
	if v, ok := c.Get("user:1"); !ok || v != "alice" {
		t.Fatalf("expected alice, got %v (%v)", v, ok)
	}

	// Inserting user:3 must evict user:2.
	c.Set("user:3", "charlie")
	if _, ok := c.Get("user:2"); ok {
		t.Fatalf("expected user:2 to be evicted")
	}
	if st := c.Stats(); st.Evictions != 1 {
		t.Fatalf("expected 1 eviction, got %d", st.Evictions)
	}

	// Prefix invalidation.
	c.Set("conv:1", "c1")
	c.DeletePrefix("user:")
	if _, ok := c.Get("user:1"); ok {
		t.Fatalf("expected user:1 invalidated by prefix")
	}
	if _, ok := c.Get("conv:1"); !ok {
		t.Fatalf("expected conv:1 to remain")
	}

	// TTL expiry.
	time.Sleep(65 * time.Millisecond)
	if _, ok := c.Get("conv:1"); ok {
		t.Fatalf("expected conv:1 to expire")
	}
}

func TestCache_ConcurrentAccess(t *testing.T) {
	c := New(64, time.Second)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				k := fmt.Sprintf("k:%d:%d", id%3, i%40)
				c.Set(k, i)
				c.Get(k)
				if i%17 == 0 {
					c.DeletePrefix(fmt.Sprintf("k:%d:", id%3))
				}
			}
		}(g)
	}
	wg.Wait()
}
