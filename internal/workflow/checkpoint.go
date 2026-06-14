package workflow

import (
	"context"
	"sync"

	"github.com/cloudwego/eino/compose"
)

// InMemoryCheckPointStore implements compose.CheckPointStore for in-memory
// checkpoint persistence. Used by ADK runners to support interrupt/resume
// for long-running Workflow agents.
type InMemoryCheckPointStore struct {
	mu   sync.RWMutex
	data map[string][]byte
}

// compile-time interface check
var _ compose.CheckPointStore = (*InMemoryCheckPointStore)(nil)

// NewInMemoryCheckPointStore creates an empty checkpoint store.
func NewInMemoryCheckPointStore() *InMemoryCheckPointStore {
	return &InMemoryCheckPointStore{
		data: make(map[string][]byte),
	}
}

// Get retrieves a checkpoint by key.
func (s *InMemoryCheckPointStore) Get(_ context.Context, key string) ([]byte, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.data[key]
	if !ok {
		return nil, false, nil
	}
	return v, true, nil
}

// Set stores a checkpoint by key.
func (s *InMemoryCheckPointStore) Set(_ context.Context, key string, checkPoint []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		s.data = make(map[string][]byte)
	}
	s.data[key] = checkPoint
	return nil
}

// Delete removes a checkpoint by key. Useful for cleanup after resume.
func (s *InMemoryCheckPointStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, key)
	return nil
}

// Keys returns all stored checkpoint keys (for introspection).
func (s *InMemoryCheckPointStore) Keys() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	keys := make([]string, 0, len(s.data))
	for k := range s.data {
		keys = append(keys, k)
	}
	return keys
}
