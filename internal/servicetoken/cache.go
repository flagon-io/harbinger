package servicetoken

import (
	"sync"
	"time"
)

// cache maps keys to values until each entry's own expiry, holding at most max: the signer's tokens to hand out again
// and the verifier's tokens already checked. It runs no goroutine: an expired entry is dropped when it's read, or
// swept when the cache is full.
type cache[V any] struct {
	mu      sync.Mutex
	max     int
	entries map[string]entry[V]
}

type entry[V any] struct {
	value   V
	expires time.Time
}

func newCache[V any](size int) *cache[V] {
	return &cache[V]{max: size, entries: make(map[string]entry[V])}
}

func (c *cache[V]) get(key string, now time.Time) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || !now.Before(e.expires) {
		delete(c.entries, key)
		var zero V
		return zero, false
	}
	return e.value, true
}

// set keeps value until expires. Full, it drops the expired entries first, then, while still past nine tenths full,
// whichever others Go's map order gives: a miss costs only the work the cache saves, so exact LRU order isn't worth
// its bookkeeping.
func (c *cache[V]) set(key string, value V, expires, now time.Time) {
	if !now.Before(expires) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, present := c.entries[key]; !present && len(c.entries) >= c.max {
		for k, e := range c.entries {
			if !now.Before(e.expires) {
				delete(c.entries, k)
			}
		}
		for k := range c.entries {
			if len(c.entries) <= c.max*9/10 {
				break
			}
			delete(c.entries, k)
		}
	}
	c.entries[key] = entry[V]{value: value, expires: expires}
}
