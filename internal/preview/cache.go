package preview

import (
	"container/list"
	"sync"
)

type Key struct {
	Path        string
	Mtime, Size int64
	Cols, Rows  int
	Backend     string
}
type cacheEntry struct {
	key    Key
	result Result
}
type Cache struct {
	mu       sync.Mutex
	capacity int
	order    *list.List
	entries  map[Key]*list.Element
}

func NewCache(capacity int) *Cache {
	return &Cache{capacity: max(1, capacity), order: list.New(), entries: make(map[Key]*list.Element)}
}
func (c *Cache) Get(key Key) (Result, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok {
		return Result{}, false
	}
	c.order.MoveToFront(e)
	return e.Value.(cacheEntry).result, true
}
func (c *Cache) Put(key Key, result Result) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[key]; ok {
		e.Value = cacheEntry{key, result}
		c.order.MoveToFront(e)
		return
	}
	c.entries[key] = c.order.PushFront(cacheEntry{key, result})
	if c.order.Len() > c.capacity {
		e := c.order.Back()
		delete(c.entries, e.Value.(cacheEntry).key)
		c.order.Remove(e)
	}
}
