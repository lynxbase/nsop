package catalog

import (
	"container/list"
	"errors"
	"io/fs"
	"sync"
)

// lazy computes a value once. Callers that ask while it is being computed
// wait for it. A failure other than a missing file is not kept, so the next
// caller tries again.
type lazy[T any] struct {
	mu   sync.Mutex
	done bool
	v    T
	err  error
}

func (l *lazy[T]) get(f func() (T, error)) (T, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done {
		return l.v, l.err
	}
	v, err := f()
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		l.v, l.err, l.done = v, err, true
	}
	return v, err
}

// lazyMap holds one lazy value per key.
type lazyMap[K comparable, V any] struct {
	mu sync.Mutex
	m  map[K]*lazy[V]
}

func (m *lazyMap[K, V]) get(k K, f func() (V, error)) (V, error) {
	m.mu.Lock()
	if m.m == nil {
		m.m = make(map[K]*lazy[V])
	}
	l, ok := m.m[k]
	if !ok {
		l = new(lazy[V])
		m.m[k] = l
	}
	m.mu.Unlock()
	return l.get(f)
}

// keep drops the entries for which ok returns false.
func (m *lazyMap[K, V]) keep(ok func(K) bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k := range m.m {
		if !ok(k) {
			delete(m.m, k)
		}
	}
}

// lru holds lazy values for at most max keys, dropping the least recently
// used.
type lru struct {
	mu  sync.Mutex
	max int
	ll  *list.List // of *lruEntry, most recent first
	m   map[any]*list.Element
}

type lruEntry struct {
	key any
	val *lazy[any]
}

func newLRU(max int) *lru {
	return &lru{max: max, ll: list.New(), m: make(map[any]*list.Element)}
}

func (c *lru) get(key any, f func() (any, error)) (any, error) {
	c.mu.Lock()
	e, ok := c.m[key]
	if ok {
		c.ll.MoveToFront(e)
	} else {
		e = c.ll.PushFront(&lruEntry{key: key, val: new(lazy[any])})
		c.m[key] = e
		for c.ll.Len() > c.max {
			last := c.ll.Back()
			c.ll.Remove(last)
			delete(c.m, last.Value.(*lruEntry).key)
		}
	}
	val := e.Value.(*lruEntry).val
	c.mu.Unlock()
	return val.get(f)
}
