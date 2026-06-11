package memory

import (
    "context"
    "fmt"
    "sync"
    "time"

    "github.com/cloudwego/eino/schema"
)

type InMemoryStore struct {
    mu       sync.RWMutex
    sessions map[string][]MessageEntry
}

type MessageEntry struct {
    Timestamp time.Time     `json:"timestamp"`
    Role      string       `json:"role"`
    Content   string       `json:"content"`
    Type      string       `json:"type"`
}

func NewInMemoryStore() *InMemoryStore {
    return &InMemoryStore{
        sessions: make(map[string][]MessageEntry),
    }
}

func (s *InMemoryStore) GetHistory(ctx context.Context, sessionID string) ([]schema.Message, error) {
    s.mu.RLock()
    defer s.RUnlock()

    entries, exists := s.sessions[sessionID]
    if !exists {
        return []schema.Message{}, nil
    }

    messages := make([]schema.Message, 0, len(entries))
    for _, entry := range entries {
        switch entry.Type {
        case "system":
            messages = append(messages, schema.SystemMessage(entry.Content))
        case "user":
            messages = append(messages, schema.UserMessage(entry.Content))
        case "assistant":
            messages = append(messages, schema.AssistantMessage(entry.Content))
        case "tool":
            messages = append(messages, schema.ToolMessage(entry.Content))
        }
    }

    return messages, nil
}

func (s *InMemoryStore) AppendMessage(ctx context.Context, sessionID string, msg schema.Message) error {
    s.mu.Lock()
    defer s.Unlock()

    var entryType string
    var content string

    switch msg.Role {
    case "system":
        entryType = "system"
        content = msg.Content
    case "user":
        entryType = "user"
        content = msg.Content
    case "assistant":
        entryType = "assistant"
        content = msg.Content
    case "tool":
        entryType = "tool"
        content = msg.Content
    default:
        return fmt.Errorf("unknown message role: %s", msg.Role)
    }

    entry := MessageEntry{
        Timestamp: time.Now(),
        Role:      msg.Role,
        Content:   content,
        Type:      entryType,
    }

    s.sessions[sessionID] = append(s.sessions[sessionID], entry)
    return nil
}
