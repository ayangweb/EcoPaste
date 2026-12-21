// Package boundedcache keeps a bounded set of keyed values in memory.
package boundedcache

import (
	"container/list"
	"sync"
)

type entry[K comparable, V any] struct {
	key   K
	value V
}

// Cache holds at most limit values and drops the oldest inserted entry
// once the limit is exceeded. It is safe for concurrent use.
//
// Only the map and list work happens under the cache lock. Callers that
// resolve a value from the disk, the database or AppKit compute it before
// calling Put, so a slow lookup never blocks another caller of the same
// cache.
type Cache[K comparable, V any] struct {
	mu    sync.RWMutex
	limit int
	evict func(K, V)
	items map[K]*list.Element
	order *list.List
}

// New returns a cache bounded to limit entries. A non-positive limit keeps
// every entry instead of evicting. evict, when set, runs before a stored
// value is dropped by eviction, replacement, Remove or Clear so the owner
// can release resources it holds for that value.
func New[K comparable, V any](limit int, evict func(K, V)) *Cache[K, V] {
	return &Cache[K, V]{
		limit: limit,
		evict: evict,
		items: make(map[K]*list.Element),
		order: list.New(),
	}
}

// Get returns the stored value and whether the key was present.
func (c *Cache[K, V]) Get(key K) (V, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	element, ok := c.items[key]
	if !ok {
		var zero V
		return zero, false
	}
	return element.Value.(*entry[K, V]).value, true
}

// Put stores value under key. An existing entry keeps its position in the
// eviction order; a new entry becomes the newest one.
func (c *Cache[K, V]) Put(key K, value V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if element, ok := c.items[key]; ok {
		current := element.Value.(*entry[K, V])
		c.release(key, current.value)
		current.value = value
		return
	}
	c.items[key] = c.order.PushBack(&entry[K, V]{key: key, value: value})
	for c.limit > 0 && c.order.Len() > c.limit {
		c.drop(c.order.Front())
	}
}

// Remove drops one entry and reports whether it was present.
func (c *Cache[K, V]) Remove(key K) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.items[key]
	if !ok {
		return false
	}
	c.drop(element)
	return true
}

// Len returns how many entries the cache holds.
func (c *Cache[K, V]) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.order.Len()
}

// Clear drops every entry.
func (c *Cache[K, V]) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for element := c.order.Front(); element != nil; element = element.Next() {
		current := element.Value.(*entry[K, V])
		c.release(current.key, current.value)
	}
	c.items = make(map[K]*list.Element)
	c.order.Init()
}

// drop removes one element and releases its value. The caller holds the lock.
func (c *Cache[K, V]) drop(element *list.Element) {
	current := element.Value.(*entry[K, V])
	delete(c.items, current.key)
	c.order.Remove(element)
	c.release(current.key, current.value)
}

// release runs the eviction hook. The caller holds the lock.
func (c *Cache[K, V]) release(key K, value V) {
	if c.evict != nil {
		c.evict(key, value)
	}
}
