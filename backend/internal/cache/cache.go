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
	pending map[string]*flight
}

func New() *Store {
	return &Store{items: make(map[string]*list.Element), pending: make(map[string]*flight)}
}
func (c *Store) Get(ctx context.Context, key string, ttl time.Duration, load func() ([]byte, int)) ([]byte, int) {
	for ctx.Err() == nil {
		c.mu.Lock()
		if node := c.items[key]; node != nil {
			e := node.Value.(*entry)
			if time.Now().Before(e.until) {
				c.order.MoveToFront(node)
				c.mu.Unlock()
				return e.data, 200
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
func (c *Store) remove(node *list.Element) {
	e := c.order.Remove(node).(*entry)
	delete(c.items, e.key)
	c.size -= len(e.data)
}

func (c *Store) load(ctx context.Context, key string, ttl time.Duration, f *flight, load func() ([]byte, int)) ([]byte, int) {
	defer func() {
		c.mu.Lock()
		delete(c.pending, key)
		f.canceled = ctx.Err() != nil || f.status == 0
		if f.status == 200 && len(f.data) <= maxBytes && ttl > 0 {
			item := entry{key, f.data, time.Now().Add(ttl)}
			// At steady capacity reuse the LRU node and its entry allocation.
			if len(c.items) == maxEntries {
				node := c.order.Back()
				old := node.Value.(*entry)
				delete(c.items, old.key)
				c.size -= len(old.data)
				*old = item
				c.order.MoveToFront(node)
				c.items[key] = node
			} else {
				c.items[key] = c.order.PushFront(&entry{key, f.data, item.until})
			}
			for c.size+len(f.data) > maxBytes {
				c.remove(c.order.Back())
			}
			c.size += len(f.data)
		}
		if f.done != nil {
			close(f.done)
		}
		c.mu.Unlock()
	}()
	f.data, f.status = load()
	return f.data, f.status
}
