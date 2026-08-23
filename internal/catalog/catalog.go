package catalog

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

type Item struct {
	ID, Name, Class string
	Rows            int64
	State           string
	Updated         time.Time
}
type Catalog struct {
	mu    sync.RWMutex
	items map[string]Item
}

func New() *Catalog { return &Catalog{items: make(map[string]Item)} }
func (c *Catalog) Put(i Item) error {
	if i.ID == "" || strings.TrimSpace(i.Name) == "" {
		return errors.New("identity required")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.items[i.ID]; ok && old.Updated.After(i.Updated) {
		return errors.New("stale update")
	}
	c.items[i.ID] = i
	return nil
}
func (c *Catalog) Get(id string) (Item, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	i, ok := c.items[id]
	return i, ok
}
func (c *Catalog) Search(q string) []Item {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]Item, 0)
	for _, i := range c.items {
		if q == "" || strings.Contains(strings.ToLower(i.Name), strings.ToLower(q)) {
			out = append(out, i)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out
}
