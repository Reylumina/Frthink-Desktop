package pccore

import "slices"

// boundedCache keeps values by id in insertion order and evicts the oldest
// entries when the entry limit or byte budget is exceeded. The entry just
// stored is never evicted, so one oversized-but-allowed value can still be
// retained. size reports each value's retained bytes.
type boundedCache[V any] struct {
	items      map[string]V
	order      []string
	bytes      int
	maxEntries int
	size       func(V) int
}

func newBoundedCache[V any](maxEntries int, size func(V) int) boundedCache[V] {
	return boundedCache[V]{
		items:      make(map[string]V),
		maxEntries: maxEntries,
		size:       size,
	}
}

// put stores value under id, replacing any previous entry, and evicts older
// entries until the cache fits maxEntries and byteBudget.
func (c *boundedCache[V]) put(id string, value V, byteBudget int) {
	c.remove(id)
	c.items[id] = value
	c.order = append(c.order, id)
	c.bytes += c.size(value)
	for len(c.items) > c.maxEntries || (c.bytes > byteBudget && len(c.items) > 1) {
		evicted := false
		for _, candidate := range c.order {
			if candidate == id {
				continue
			}
			if _, ok := c.items[candidate]; !ok {
				continue
			}
			c.remove(candidate)
			evicted = true
			break
		}
		if !evicted {
			break
		}
	}
}

func (c *boundedCache[V]) remove(id string) {
	value, ok := c.items[id]
	if !ok {
		return
	}
	c.bytes = max(0, c.bytes-c.size(value))
	delete(c.items, id)
	c.order = slices.DeleteFunc(c.order, func(item string) bool {
		return item == id
	})
}

func (c *boundedCache[V]) clear() {
	c.items = make(map[string]V)
	c.order = nil
	c.bytes = 0
}
