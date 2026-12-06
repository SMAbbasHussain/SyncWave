package cache

import (
	"container/list"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type entry struct {
	key       string
	value     any
	expiresAt time.Time
}

// Stats exposes runtime cache hit/miss metrics.
type Stats struct {
	Hits      uint64 `json:"hits"`
	Misses    uint64 `json:"misses"`
	Evictions uint64 `json:"evictions"`
	Size      int    `json:"size"`
}

// Cache is a thread-safe bounded LRU + TTL in-memory cache with prefix invalidation.
type Cache struct {
	mu         sync.Mutex
	maxEntries int
	defaultTTL time.Duration
	ll         *list.List
	items      map[string]*list.Element
	hits       atomic.Uint64
	misses     atomic.Uint64
	evictions  atomic.Uint64
}

// New creates a new bounded LRU+TTL cache.
func New(maxEntries int, defaultTTL time.Duration) *Cache {
	if maxEntries <= 0 {
		maxEntries = 1024
	}
	if defaultTTL <= 0 {
		defaultTTL = 30 * time.Second
	}
	return &Cache{
		maxEntries: maxEntries,
		defaultTTL: defaultTTL,
		ll:         list.New(),
		items:      make(map[string]*list.Element, maxEntries),
	}
}

// Get retrieves a non-expired value and promotes it to MRU.
func (c *Cache) Get(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	elem, ok := c.items[key]
	if !ok {
		c.misses.Add(1)
		return nil, false
	}
	ent := elem.Value.(*entry)
	if time.Now().After(ent.expiresAt) {
		c.removeElementLocked(elem)
		c.misses.Add(1)
		return nil, false
	}
	c.ll.MoveToFront(elem)
	c.hits.Add(1)
	return ent.value, true
}

// Set stores a value with the default TTL.
func (c *Cache) Set(key string, value any) {
	c.SetWithTTL(key, value, c.defaultTTL)
}

// SetWithTTL stores a value with an explicit TTL.
func (c *Cache) SetWithTTL(key string, value any, ttl time.Duration) {
	if ttl <= 0 {
		ttl = c.defaultTTL
	}
	exp := time.Now().Add(ttl)

	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, ok := c.items[key]; ok {
		ent := elem.Value.(*entry)
		ent.value = value
		ent.expiresAt = exp
		c.ll.MoveToFront(elem)
		return
	}

	elem := c.ll.PushFront(&entry{
		key:       key,
		value:     value,
		expiresAt: exp,
	})
	c.items[key] = elem

	for c.ll.Len() > c.maxEntries {
		back := c.ll.Back()
		if back == nil {
			break
		}
		c.removeElementLocked(back)
		c.evictions.Add(1)
	}
}

// Delete removes a single key from the cache.
func (c *Cache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.items[key]; ok {
		c.removeElementLocked(elem)
	}
}

// DeletePrefix invalidates all entries whose key begins with prefix.
func (c *Cache) DeletePrefix(prefix string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, elem := range c.items {
		if strings.HasPrefix(k, prefix) {
			c.removeElementLocked(elem)
		}
	}
}

// Clear removes every entry from the cache.
func (c *Cache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ll.Init()
	clear(c.items)
}

// Stats returns a snapshot of cache performance counters.
func (c *Cache) Stats() Stats {
	c.mu.Lock()
	size := c.ll.Len()
	c.mu.Unlock()
	return Stats{
		Hits:      c.hits.Load(),
		Misses:    c.misses.Load(),
		Evictions: c.evictions.Load(),
		Size:      size,
	}
}

func (c *Cache) removeElementLocked(elem *list.Element) {
	ent := elem.Value.(*entry)
	delete(c.items, ent.key)
	c.ll.Remove(elem)
}
