package opencode

import (
	"context"
	"sync"
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/runtime"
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
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.data[id]
	return value, ok
}

func (s *Store) Put(c *OpenCodeRuntimeConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c.LastActivity = time.Now()
	s.data[c.Command.WorkloadId] = c
}

func (s *Store) Touch(_ context.Context, id uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.data[id]; ok {
		c.LastActivity = time.Now()
	}
}

func (s *Store) Remove(id uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, id)
}

func (s *Store) Activities() []runtime.WorkloadActivity {
	s.mu.Lock()
	defer s.mu.Unlock()
	activities := make([]runtime.WorkloadActivity, 0, len(s.data))
	for id, c := range s.data {
		activities = append(activities, runtime.WorkloadActivity{
			WorkloadId:   id,
			LastActivity: c.LastActivity,
		})
	}
	return activities
}
