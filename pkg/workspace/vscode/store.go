package vscode

import (
	"context"
	"sync"
	"uuid"
)

type Store struct {
	mu   *sync.Mutex
	data map[uuid.UUID]*VsCodeRuntimeConfig
}

func NewStore() *Store {
	return &Store{
		data: make(map[uuid.UUID]*VsCodeRuntimeConfig),
		mu:   &sync.Mutex{},
	}
}

func (s *Store) Get(ctx context.Context, id uuid.UUID) (*VsCodeRuntimeConfig, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.data[id]
	return value, ok
}

func (s *Store) Put(c *VsCodeRuntimeConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[c.Command.WorkloadId] = c
}
