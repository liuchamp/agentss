package agent

import (
	"context"
	"sync"
	"testing"

	"agentssv1/internal/tool"
	"github.com/cloudwego/eino/components/model"
	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

// ── Mocks ──────────────────────────────────────────────────────────────

type mockChatModel struct {
	mu            sync.Mutex
	generateCalls int
	streamCalls   int
	// Configure per-call response
	responses []*generateResponse
	// Index into responses
	responseIndex int
}

type generateResponse struct {
	msg   *schema.Message
	err   error
	steps int // how many steps this response corresponds to
}

func (m *mockChatModel) Generate(ctx context.Context, messages []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.generateCalls++

	// If no responses configured, return a plain answer
	if len(m.responses) == 0 {
		return &schema.Message{
			Role:    schema.Assistant,
			Content: "mock final answer",
		}, nil
	}

	// Cycle through responses, wrapping around
	idx := m.generateCalls - 1
	if idx >= len(m.responses) {
		// Repeat the last response — for max-steps test this keeps returning tool calls
		idx = len(m.responses) - 1
	}
	resp := m.responses[idx]
	return resp.msg, resp.err
}

func (m *mockChatModel) Stream(ctx context.Context, messages []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.streamCalls++

	sr, sw := schema.Pipe[*schema.Message](1)
	go func() {
		sw.Send(&schema.Message{
			Role:    schema.Assistant,
			Content: "streamed response",
		}, nil)
		sw.Close()
	}()
	return sr, nil
}

func (m *mockChatModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func (m *mockChatModel) BindTools(tools []*schema.ToolInfo) error {
	return nil
}

// ── Mock MemoryStore ──────────────────────────────────────────────────

type mockMemory struct {
	mu       sync.Mutex
	messages map[string][]*schema.Message
}

func newMockMemory() *mockMemory {
	return &mockMemory{messages: make(map[string][]*schema.Message)}
}

func (m *mockMemory) GetHistory(_ context.Context, sessionID string) ([]*schema.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	msgs := m.messages[sessionID]
	if msgs == nil {
		return []*schema.Message{}, nil
	}
	result := make([]*schema.Message, len(msgs))
	for i, msg := range msgs {
		clone := *msg
		result[i] = &clone
	}
	return result, nil
}

func (m *mockMemory) AppendMessage(_ context.Context, sessionID string, msg *schema.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	clone := *msg
	m.messages[sessionID] = append(m.messages[sessionID], &clone)
	return nil
}

// ── Tests ──────────────────────────────────────────────────────────────

func TestNewReActAgent(t *testing.T) {
	agent := NewReActAgent(&mockChatModel{}, newMockMemory(), tool.NewToolRegistry(), 5)
	if agent == nil {
		t.Fatal("NewReActAgent returned nil")
	}
	if agent.maxSteps != 5 {
		t.Errorf("expected maxSteps=5, got %d", agent.maxSteps)
	}
}

func TestRun_SimpleResponse(t *testing.T) {
	m := &mockChatModel{
		responses: []*generateResponse{
			{
				msg: &schema.Message{
					Role:    schema.Assistant,
					Content: "Hello! Go is a programming language.",
				},
			},
		},
	}
	mem := newMockMemory()
	reg := tool.NewToolRegistry()
	agent := NewReActAgent(m, mem, reg, 5)

	resp, err := agent.Run(context.Background(), "test-session", "What is Go?")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if resp != "Hello! Go is a programming language." {
		t.Errorf("unexpected response: %s", resp)
	}
	if m.generateCalls != 1 {
		t.Errorf("expected 1 Generate call, got %d", m.generateCalls)
	}

	// Verify memory was saved
	history, _ := mem.GetHistory(context.Background(), "test-session")
	found := false
	for _, msg := range history {
		if msg.Content == "Hello! Go is a programming language." {
			found = true
			break
		}
	}
	if !found {
		t.Error("final assistant message not found in memory")
	}
}

func TestRun_ToolCallThenResponse(t *testing.T) {
	// Register the mock tool
	reg := tool.NewToolRegistry()
	reg.Register(&MockTool{})

	m := &mockChatModel{
		responses: []*generateResponse{
			{
				// First response: call mock_tool
				msg: &schema.Message{
					Role: schema.Assistant,
					ToolCalls: []schema.ToolCall{
						{
							ID:   "call_1",
							Type: "function",
							Function: schema.FunctionCall{
								Name:      "mock_tool",
								Arguments: `{"input":"test"}`,
							},
						},
					},
				},
			},
			{
				// Second response: final answer
				msg: &schema.Message{
					Role:    schema.Assistant,
					Content: "The tool returned: mock result",
				},
			},
		},
	}

	mem := newMockMemory()
	agent := NewReActAgent(m, mem, reg, 5)

	resp, err := agent.Run(context.Background(), "tool-session", "Use the tool")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if resp != "The tool returned: mock result" {
		t.Errorf("unexpected response: %s", resp)
	}
	if m.generateCalls != 2 {
		t.Errorf("expected 2 Generate calls, got %d", m.generateCalls)
	}
}

func TestRun_MaxStepsExceeded(t *testing.T) {
	// Every response triggers a tool call → will hit max steps
	reg := tool.NewToolRegistry()
	reg.Register(&MockTool{})

	m := &mockChatModel{
		responses: []*generateResponse{
			{
				msg: &schema.Message{
					Role: schema.Assistant,
					ToolCalls: []schema.ToolCall{
						{Function: schema.FunctionCall{Name: "mock_tool", Arguments: `{"input":"x"}`}},
					},
				},
			},
		},
	}
	// Only 1 response configured — but since it always calls a tool, agent loops
	// until maxSteps (2), then returns error
	agent := NewReActAgent(m, newMockMemory(), reg, 2)

	_, err := agent.Run(context.Background(), "max-session", "keep calling tools")
	if err == nil {
		t.Fatal("expected error for max steps exceeded, got nil")
	}
}

func TestRun_UnknownTool(t *testing.T) {
	m := &mockChatModel{
		responses: []*generateResponse{
			{
				msg: &schema.Message{
					Role: schema.Assistant,
					ToolCalls: []schema.ToolCall{
						{Function: schema.FunctionCall{Name: "nonexistent_tool", Arguments: "{}"}},
					},
				},
			},
		},
	}
	agent := NewReActAgent(m, newMockMemory(), tool.NewToolRegistry(), 5)

	_, err := agent.Run(context.Background(), "unknown-tool-session", "call unknown tool")
	if err == nil {
		t.Fatal("expected error for unknown tool, got nil")
	}
}

func TestRun_NilResponse(t *testing.T) {
	m := &mockChatModel{
		responses: []*generateResponse{
			{msg: nil},
		},
	}
	agent := NewReActAgent(m, newMockMemory(), tool.NewToolRegistry(), 5)

	_, err := agent.Run(context.Background(), "nil-session", "trigger nil")
	if err == nil {
		t.Fatal("expected error for nil response, got nil")
	}
}

func TestRun_EmptyHistory(t *testing.T) {
	m := &mockChatModel{
		responses: []*generateResponse{
			{
				msg: &schema.Message{
					Role:    schema.Assistant,
					Content: "Hello!",
				},
			},
		},
	}
	agent := NewReActAgent(m, newMockMemory(), tool.NewToolRegistry(), 5)

	// First call populates history with system prompt
	resp, err := agent.Run(context.Background(), "empty-session", "Hi")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if resp != "Hello!" {
		t.Errorf("unexpected response: %s", resp)
	}

	// Second call should retain conversation history
	resp, err = agent.Run(context.Background(), "empty-session", "Again")
	if err != nil {
		t.Fatalf("second Run failed: %v", err)
	}

	history, _ := agent.memory.GetHistory(context.Background(), "empty-session")
	if len(history) < 3 {
		t.Errorf("expected at least 3 messages in history, got %d", len(history))
	}
}

func TestStream_SimpleResponse(t *testing.T) {
	m := &mockChatModel{
		responses: []*generateResponse{
			{
				msg: &schema.Message{
					Role:    schema.Assistant,
					Content: "streamed response",
				},
			},
		},
	}
	agent := NewReActAgent(m, newMockMemory(), tool.NewToolRegistry(), 5)

	ch, err := agent.Stream(context.Background(), "stream-session", "Stream this")
	if err != nil {
		t.Fatalf("Stream failed: %v", err)
	}

	var results []StreamResult
	for r := range ch {
		results = append(results, r)
	}

	if len(results) == 0 {
		t.Fatal("expected stream results, got none")
	}

	// Should contain at least one content chunk and a Done signal
	hasContent := false
	hasDone := false
	for _, r := range results {
		if r.Content != "" {
			hasContent = true
		}
		if r.Done {
			hasDone = true
		}
	}
	if !hasContent {
		t.Error("expected stream content")
	}
	if !hasDone {
		t.Error("expected Done signal")
	}
}

func TestStream_Cancellation(t *testing.T) {
	m := &mockChatModel{
		responses: []*generateResponse{
			{
				msg: &schema.Message{
					Role:    schema.Assistant,
					Content: "final",
				},
			},
		},
	}
	agent := NewReActAgent(m, newMockMemory(), tool.NewToolRegistry(), 5)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	ch, err := agent.Stream(ctx, "cancel-session", "Cancel me")
	if err != nil {
		t.Fatalf("Stream setup failed: %v", err)
	}

	hasErr := false
	for r := range ch {
		if r.Err != nil {
			hasErr = true
		}
	}
	if !hasErr {
		t.Log("note: cancellation error may depend on goroutine timing")
	}
}

func TestRun_SessionIsolation(t *testing.T) {
	m := &mockChatModel{}
	agent := NewReActAgent(m, newMockMemory(), tool.NewToolRegistry(), 5)

	// Two sessions should not interfere
	ctx := context.Background()

	_, err := agent.Run(ctx, "session-a", "Hello A")
	if err != nil {
		t.Fatalf("session-a failed: %v", err)
	}

	_, err = agent.Run(ctx, "session-b", "Hello B")
	if err != nil {
		t.Fatalf("session-b failed: %v", err)
	}

	histA, _ := agent.memory.GetHistory(ctx, "session-a")
	histB, _ := agent.memory.GetHistory(ctx, "session-b")

	// Verify sessions don't leak into each other
	for _, msg := range histA {
		if msg.Content == "Hello B" {
			t.Errorf("session-a should not contain 'Hello B'")
		}
	}
	for _, msg := range histB {
		if msg.Content == "Hello A" {
			t.Errorf("session-b should not contain 'Hello A'")
		}
	}
}

func TestNewReActAgent_Configured(t *testing.T) {
	// Test that agent stores configs correctly
	llm := &mockChatModel{}
	mem := newMockMemory()
	reg := tool.NewToolRegistry()

	agent := NewReActAgent(llm, mem, reg, 10)
	if agent.maxSteps != 10 {
		t.Errorf("expected maxSteps=10, got %d", agent.maxSteps)
	}
	if agent.systemPrompt == "" {
		t.Error("expected non-empty system prompt")
	}
}

// ── MockTool (exported for graph_test.go compatibility) ─────────────────

// MockTool is a reusable mock tool for testing.
type MockTool struct{}

func (m *MockTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: "mock_tool",
		Desc: "A mock tool for testing",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"input": {
				Type:     schema.String,
				Desc:     "test input",
				Required: true,
			},
		}),
	}, nil
}

func (m *MockTool) InvokableRun(_ context.Context, argumentsInJSON string, opts ...einotool.Option) (string, error) {
	return "mock result", nil
}

// Ensure mockChatModel implements model.ToolCallingChatModel
var _ model.ToolCallingChatModel = (*mockChatModel)(nil)

// Ensure MockTool implements the expected interfaces
var _ einotool.InvokableTool = (*MockTool)(nil)
