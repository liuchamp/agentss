package memory

import (
	"context"
	"sync"
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestNewInMemoryStore(t *testing.T) {
	s := NewInMemoryStore()
	if s == nil {
		t.Fatal("NewInMemoryStore() returned nil")
	}
}

func TestGetHistory_Empty(t *testing.T) {
	s := NewInMemoryStore()
	msgs, err := s.GetHistory(context.Background(), "session-empty")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(msgs) != 0 {
		t.Fatalf("expected empty history, got %d messages", len(msgs))
	}
}

func TestAppendAndGet(t *testing.T) {
	s := NewInMemoryStore()
	ctx := context.Background()

	msgs := []*schema.Message{
		schema.UserMessage("hello"),
		schema.AssistantMessage("hi there", nil),
	}

	for _, msg := range msgs {
		if err := s.AppendMessage(ctx, "session-1", msg); err != nil {
			t.Fatalf("AppendMessage error: %v", err)
		}
	}

	history, err := s.GetHistory(ctx, "session-1")
	if err != nil {
		t.Fatalf("GetHistory error: %v", err)
	}

	if len(history) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(history))
	}

	if history[0].Content != "hello" {
		t.Errorf("expected 'hello', got '%s'", history[0].Content)
	}
	if history[1].Content != "hi there" {
		t.Errorf("expected 'hi there', got '%s'", history[1].Content)
	}
}

func TestConcurrentAccess(t *testing.T) {
	s := NewInMemoryStore()
	ctx := context.Background()

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			msg := schema.UserMessage("msg")
			if err := s.AppendMessage(ctx, "concurrent-session", msg); err != nil {
				t.Errorf("AppendMessage error: %v", err)
			}
		}(i)
	}
	wg.Wait()

	history, err := s.GetHistory(ctx, "concurrent-session")
	if err != nil {
		t.Fatalf("GetHistory error: %v", err)
	}

	if len(history) != 10 {
		t.Errorf("expected 10 messages, got %d", len(history))
	}
}

func TestIsolationBetweenSessions(t *testing.T) {
	s := NewInMemoryStore()
	ctx := context.Background()

	s.AppendMessage(ctx, "session-a", schema.UserMessage("hello from a")) //nolint:errcheck
	s.AppendMessage(ctx, "session-b", schema.UserMessage("hello from b")) //nolint:errcheck

	historyA, _ := s.GetHistory(ctx, "session-a")
	historyB, _ := s.GetHistory(ctx, "session-b")

	if len(historyA) != 1 || len(historyB) != 1 {
		t.Fatalf("expected 1 message each, got A:%d B:%d", len(historyA), len(historyB))
	}

	if historyA[0].Content != "hello from a" {
		t.Errorf("unexpected content: %s", historyA[0].Content)
	}
	if historyB[0].Content != "hello from b" {
		t.Errorf("unexpected content: %s", historyB[0].Content)
	}
}
