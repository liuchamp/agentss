package workflow

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

// mockChatModel implements model.ToolCallingChatModel for testing.
type mockChatModel struct {
	model.ToolCallingChatModel
	generateFn func(ctx context.Context, messages []*schema.Message, opts ...model.Option) (*schema.Message, error)
}

func (m *mockChatModel) Generate(ctx context.Context, messages []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if m.generateFn != nil {
		return m.generateFn(ctx, messages, opts...)
	}
	return &schema.Message{Role: schema.Assistant, Content: "mock response"}, nil
}

func (m *mockChatModel) Stream(ctx context.Context, messages []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}

func (m *mockChatModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func (m *mockChatModel) BindTools(tools []*schema.ToolInfo) error {
	return nil
}

// mockTool implements tool.InvokableTool for testing.
type mockTool struct{}

func (m *mockTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: "mock_tool",
		Desc: "mock tool for testing",
	}, nil
}

func (m *mockTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	return "mock search result", nil
}

// compile-time interface check
var _ tool.InvokableTool = (*mockTool)(nil)

func TestReportWorkflow_Handler(t *testing.T) {
	cm := &mockChatModel{}
	var mt mockTool

	handler, err := NewReportWorkflow(context.Background(), cm, &mt)
	if err != nil {
		t.Fatalf("NewReportWorkflow failed: %v", err)
	}
	if handler == nil {
		t.Fatal("expected non-nil handler")
	}

	// invoke with valid input
	input, _ := json.Marshal(ReportInput{Topic: "Go programming"})
	output, err := handler(context.Background(), input)
	if err != nil {
		t.Fatalf("handler invoke failed: %v", err)
	}
	var result ReportOutput
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("unmarshal output failed: %v", err)
	}
	if result.Report == "" {
		t.Error("expected non-empty report")
	}
}

func TestReportWorkflow_EmptyTopic(t *testing.T) {
	cm := &mockChatModel{}
	var mt mockTool
	handler, err := NewReportWorkflow(context.Background(), cm, &mt)
	if err != nil {
		t.Fatalf("NewReportWorkflow failed: %v", err)
	}

	_, err = handler(context.Background(), json.RawMessage(`{"topic":""}`))
	if err == nil {
		t.Error("expected error for empty topic")
	}
}

func TestRAGWorkflow_Handler(t *testing.T) {
	cm := &mockChatModel{}
	retriever := func(ctx context.Context, query string) ([]*schema.Document, error) {
		return []*schema.Document{
			{Content: "Go is a programming language by Google.", MetaData: map[string]any{"source": "wiki"}},
		}, nil
	}

	handler, err := NewRAGWorkflow(context.Background(), cm, retriever)
	if err != nil {
		t.Fatalf("NewRAGWorkflow failed: %v", err)
	}
	if handler == nil {
		t.Fatal("expected non-nil handler")
	}

	input, _ := json.Marshal(RAGInput{Question: "What is Go?"})
	output, err := handler(context.Background(), input)
	if err != nil {
		t.Fatalf("handler invoke failed: %v", err)
	}
	var result RAGOutput
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("unmarshal output failed: %v", err)
	}
	if result.Answer == "" {
		t.Error("expected non-empty answer")
	}
}

func TestRAGWorkflow_EmptyQuestion(t *testing.T) {
	cm := &mockChatModel{}
	handler, err := NewRAGWorkflow(context.Background(), cm, func(ctx context.Context, query string) ([]*schema.Document, error) {
		return nil, nil
	})
	if err != nil {
		t.Fatalf("NewRAGWorkflow failed: %v", err)
	}

	_, err = handler(context.Background(), json.RawMessage(`{"question":""}`))
	if err == nil {
		t.Error("expected error for empty question")
	}
}
