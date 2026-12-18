package cache

import (
	"container/list"
	"context"
	"sync"
	"time"
)

const (
	maxBytes   = 64 << 20
	maxEntries = 1024
)

type entry struct {
	key   string
	data  []byte
	until time.Time
}
type flight struct {
	done     chan struct{}
	data     []byte
	status   int
	canceled bool
}

// Store owns immutable response bytes. Most recently used entries are at the front.
type Store struct {
	mu      sync.Mutex
	items   map[string]*list.Element
	order   list.List
	size    int
	budget  int
	sweep   *list.Element
	pending map[string]*flight
}

func New() *Store {
	return WithBudget(maxBytes)
}
func WithBudget(bytes int) *Store {
	return &Store{budget: bytes, items: make(map[string]*list.Element), pending: make(map[string]*flight)}
}
func (c *Store) Get(ctx context.Context, key string, ttl time.Duration, load func() ([]byte, int)) ([]byte, int) {
	if len(key) > 8192 {
		return nil, 400
	}
	for ctx.Err() == nil {
		c.mu.Lock()
		now := time.Now()
		c.expire(now)
		if node := c.items[key]; node != nil {
			e := node.Value.(*entry)
			if now.Before(e.until) {
				c.advance(node)
				c.order.MoveToFront(node)
				// Eviction may reuse the entry as soon as the lock is released.
				data := e.data
				c.mu.Unlock()
				return data, 200
			}
			c.remove(node)
		}
		if f := c.pending[key]; f != nil {
			// Uncontended loads need no notification channel.
			if f.done == nil {
				f.done = make(chan struct{})
			}
			c.mu.Unlock()
			select {
			case <-f.done:
				if f.canceled {
					continue
				}
				return f.data, f.status
			case <-ctx.Done():
				return nil, 504
			}
		}
		f := &flight{}
		c.pending[key] = f
		c.mu.Unlock()
		return c.load(ctx, key, ttl, f, load)
	}
	return nil, 504
}

// Inspect at most two nodes per access. A moving cursor reaches short-lived
// entries even when the oldest entry has a long TTL. The caller holds mu.
func (c *Store) expire(now time.Time) {
	for range 2 {
		if c.sweep == nil {
			c.sweep = c.order.Back()
		}
		node := c.sweep
		if node == nil {
			return
		}
		c.advance(node)
		if !now.Before(node.Value.(*entry).until) {
			c.remove(node)
		}
		if c.sweep == nil {
			return
		}
	}
}
func (c *Store) advance(node *list.Element) {
	if c.sweep == node {
		c.sweep = node.Prev()
	}
}
func (c *Store) remove(node *list.Element) {
	c.advance(node)
	e := c.order.Remove(node).(*entry)
	delete(c.items, e.key)
	c.size -= cap(e.data) + len(e.key)
}

func (c *Store) load(ctx context.Context, key string, ttl time.Duration, f *flight, load func() ([]byte, int)) ([]byte, int) {
	defer func() {
		c.mu.Lock()
		delete(c.pending, key)
		f.canceled = ctx.Err() != nil || f.status == 0
		if !f.canceled && f.status == 200 && (cap(f.data)+len(key)) <= c.budget && ttl > 0 {
			item := entry{key, f.data, time.Now().Add(ttl)}
			// At steady capacity reuse the LRU node and its entry allocation.
			if len(c.items) == maxEntries {
				node := c.order.Back()
				c.advance(node)
				old := node.Value.(*entry)
				delete(c.items, old.key)
				c.size -= cap(old.data) + len(old.key)
				*old = item
				c.order.MoveToFront(node)
				c.items[key] = node
			} else {
				c.items[key] = c.order.PushFront(&entry{key, f.data, item.until})
			}
			for c.size+(cap(f.data)+len(key)) > c.budget {
				c.remove(c.order.Back())
			}
			c.size += (cap(f.data) + len(key))
		}
		if f.done != nil {
			close(f.done)
		}
		c.mu.Unlock()
	}()
	f.data, f.status = load()
	return f.data, f.status
}
