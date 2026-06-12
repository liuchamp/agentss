package tool

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

type testTool struct {
	name string
	desc string
}

func (t *testTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: t.name,
		Desc: t.desc,
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"query": {
				Type:     schema.String,
				Desc:     "test param",
				Required: true,
			},
		}),
	}, nil
}

func (t *testTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	return "ran: " + t.name, nil
}

func TestNewToolRegistry(t *testing.T) {
	tr := NewToolRegistry()
	if tr == nil {
		t.Fatal("NewToolRegistry() returned nil")
	}
}

func TestRegisterAndGet(t *testing.T) {
	tr := NewToolRegistry()
	tt := &testTool{name: "test_tool", desc: "A test tool"}
	tr.Register(tt)

	retrieved := tr.Get("test_tool")
	if retrieved == nil {
		t.Fatal("expected to find tool, got nil")
	}

	result, err := retrieved.InvokableRun(context.Background(), `{"query":"test"}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != "ran: test_tool" {
		t.Errorf("expected 'ran: test_tool', got '%s'", result)
	}
}

func TestGet_nonexistent(t *testing.T) {
	tr := NewToolRegistry()
	retrieved := tr.Get("nonexistent")
	if retrieved != nil {
		t.Errorf("expected nil for nonexistent tool, got %v", retrieved)
	}
}

func TestDefinitions(t *testing.T) {
	tr := NewToolRegistry()
	tr.Register(&testTool{name: "tool_a", desc: "Tool A"})
	tr.Register(&testTool{name: "tool_b", desc: "Tool B"})

	defs := tr.Definitions(context.Background())
	if len(defs) != 2 {
		t.Fatalf("expected 2 definitions, got %d", len(defs))
	}

	names := make(map[string]bool)
	for _, d := range defs {
		names[d.Name] = true
	}
	if !names["tool_a"] || !names["tool_b"] {
		t.Errorf("missing tools in definitions: %v", names)
	}
}

func TestWebSearchTool(t *testing.T) {
	w := &WebSearchTool{}
	ctx := context.Background()

	info, err := w.Info(ctx)
	if err != nil {
		t.Fatalf("Info error: %v", err)
	}
	if info.Name != "web_search" {
		t.Errorf("expected name 'web_search', got '%s'", info.Name)
	}

	args, _ := json.Marshal(map[string]string{"query": "test search"})
	result, err := w.InvokableRun(ctx, string(args))
	if err != nil {
		t.Fatalf("InvokableRun error: %v", err)
	}
	if result == "" {
		t.Error("expected non-empty result")
	}
}
