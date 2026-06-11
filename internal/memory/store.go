package memory

import (
	"context"
	"sync"

	"github.com/cloudwego/eino/schema"
)

type InMemoryStore struct {
	mu       sync.RWMutex
	sessions map[string][]*schema.Message
}

func NewInMemoryStore() *InMemoryStore {
	return &InMemoryStore{
		sessions: make(map[string][]*schema.Message),
	}
}

func (s *InMemoryStore) GetHistory(ctx context.Context, sessionID string) ([]*schema.Message, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entries, exists := s.sessions[sessionID]
	if !exists {
		return []*schema.Message{}, nil
	}

	result := make([]*schema.Message, len(entries))
	for i, msg := range entries {
		clone := *msg
		result[i] = &clone
	}
	return result, nil
}

func (s *InMemoryStore) AppendMessage(ctx context.Context, sessionID string, msg *schema.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	clone := *msg
	s.sessions[sessionID] = append(s.sessions[sessionID], &clone)
	return nil
}
