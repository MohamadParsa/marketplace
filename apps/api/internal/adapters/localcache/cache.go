package localcache

import (
	"container/list"
	"context"
	"errors"
	"sync"
	"time"
)

var errMiss = errors.New("cache miss")

type entry struct {
	key     string
	value   []byte
	expires time.Time
}

// Store bounds per-instance public cache memory as well as the number of keys.
type Store struct {
	mu       sync.Mutex
	items    map[string]*list.Element
	recent   list.List
	bytes    int
	maxBytes int
	maxItems int
}

func New(maxBytes, maxItems int) *Store {
	return &Store{items: make(map[string]*list.Element), maxBytes: maxBytes, maxItems: maxItems}
}

func (s *Store) Get(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	item := s.items[key]
	if item == nil {
		return nil, errMiss
	}
	value := item.Value.(entry)
	if !time.Now().Before(value.expires) {
		s.remove(item)
		return nil, errMiss
	}
	s.recent.MoveToFront(item)
	return value.value, nil
}

func (s *Store) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if item := s.items[key]; item != nil {
		s.remove(item)
	}
	if ttl <= 0 || s.maxItems <= 0 || len(value)+len(key) > s.maxBytes {
		return nil
	}
	s.items[key] = s.recent.PushFront(entry{key, append([]byte(nil), value...), time.Now().Add(ttl)})
	s.bytes += len(key) + len(value)
	for s.bytes > s.maxBytes || len(s.items) > s.maxItems {
		s.remove(s.recent.Back())
	}
	return nil
}

func (s *Store) remove(item *list.Element) {
	value := item.Value.(entry)
	s.bytes -= len(value.key) + len(value.value)
	delete(s.items, value.key)
	s.recent.Remove(item)
}
