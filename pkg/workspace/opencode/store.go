package opencode

import (
	"context"
	"sync"
	"uuid"
)

type Store struct {
	mu   *sync.Mutex
	data map[uuid.UUID]*OpenCodeRuntimeConfig
}

func NewStore() *Store {
	return &Store{
		data: make(map[uuid.UUID]*OpenCodeRuntimeConfig),
		mu:   &sync.Mutex{},
	}
}

func (s *Store) Get(ctx context.Context, id uuid.UUID) (*OpenCodeRuntimeConfig, bool) {
	value, ok := s.data[id]
	return value, ok
}

func (s *Store) Put(c *OpenCodeRuntimeConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[c.Command.WorkloadId] = c
}
