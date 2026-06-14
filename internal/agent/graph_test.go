package agent

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

func TestNewReActGraph_CompilesWithNoTools(t *testing.T) {
	ctx := context.Background()

	cm := &mockChatModel{}
	memory := newMockMemory()

	runnable, err := NewReActGraph(ctx, cm, []tool.BaseTool{}, memory, 5)
	if err != nil {
		t.Fatalf("NewReActGraph (no tools) failed: %v", err)
	}
	if runnable == nil {
		t.Fatal("expected non-nil runnable")
	}
}

func TestNewReActGraph_MemoryLoadedHistory(t *testing.T) {
	ctx := context.Background()
	memory := newMockMemory()

	// Pre-populate memory with a past conversation
	_ = memory.AppendMessage(ctx, "existing-session", schema.UserMessage("previous question"))
	_ = memory.AppendMessage(ctx, "existing-session", schema.AssistantMessage("previous answer", nil))

	cm := &mockChatModel{
		responses: []*generateResponse{
			{
				msg: &schema.Message{
					Role:    schema.Assistant,
					Content: "Answer based on history",
				},
			},
		},
	}

	runnable, err := NewReActGraph(ctx, cm, []tool.BaseTool{}, memory, 5)
	if err != nil {
		t.Fatalf("NewReActGraph failed: %v", err)
	}

	// Run the graph with existing session
	input := &GraphAgentInput{
		UserInput:    "new question",
		SessionID:    "existing-session",
		SystemPrompt: "You are a helpful assistant.",
	}
	result, err := runnable.Invoke(ctx, input)
	if err != nil {
		t.Fatalf("Invoke failed: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if result.Content != "Answer based on history" {
		t.Errorf("expected 'Answer based on history', got '%s'", result.Content)
	}
}

func TestNewReActGraph_MemorySavesMessages(t *testing.T) {
	ctx := context.Background()
	memory := newMockMemory()

	cm := &mockChatModel{
		responses: []*generateResponse{
			{
				msg: &schema.Message{
					Role:    schema.Assistant,
					Content: "This is a test response",
				},
			},
		},
	}

	runnable, err := NewReActGraph(ctx, cm, []tool.BaseTool{}, memory, 5)
	if err != nil {
		t.Fatalf("NewReActGraph failed: %v", err)
	}

	input := &GraphAgentInput{
		UserInput:    "test input",
		SessionID:    "memory-save-session",
		SystemPrompt: "You are a helpful assistant.",
	}
	_, err = runnable.Invoke(ctx, input)
	if err != nil {
		t.Fatalf("Invoke failed: %v", err)
	}

	// Verify memory was written
	history, err := memory.GetHistory(ctx, "memory-save-session")
	if err != nil {
		t.Fatalf("GetHistory: %v", err)
	}

	// Should have user message + assistant message
	if len(history) < 2 {
		t.Fatalf("expected at least 2 messages in memory, got %d", len(history))
	}

	// First message should be user input
	if history[0].Role != schema.User {
		t.Errorf("expected first role to be User, got %v", history[0].Role)
	}

	// Last message should be assistant response
	lastMsg := history[len(history)-1]
	if lastMsg.Content != "This is a test response" {
		t.Errorf("expected last message content 'This is a test response', got '%s'", lastMsg.Content)
	}
}
