package tool

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

// testTool is a minimal mock tool for testing the registry.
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

func TestRegister_EmptyName(t *testing.T) {
	tr := NewToolRegistry()
	tt := &testTool{name: "", desc: "tool with no name"}
	tr.Register(tt) // should log and skip, not panic

	retrieved := tr.Get("")
	if retrieved != nil {
		t.Error("tool with empty name should not be registered")
	}
}

func TestRegister_DuplicateName_Overwrites(t *testing.T) {
	tr := NewToolRegistry()
	tr.Register(&testTool{name: "overwrite_test", desc: "original"})
	tr.Register(&testTool{name: "overwrite_test", desc: "replacement"})

	retrieved := tr.Get("overwrite_test")
	if retrieved == nil {
		t.Fatal("expected tool after overwrite")
	}

	result, err := retrieved.InvokableRun(context.Background(), `{"query":"test"}`)
	if err != nil {
		t.Fatalf("InvokableRun error: %v", err)
	}
	// The last registered tool with the same name should win
	if result != "ran: overwrite_test" {
		t.Errorf("expected 'ran: overwrite_test', got '%s'", result)
	}
}

func TestDefinitions_Sorted(t *testing.T) {
	tr := NewToolRegistry()
	tr.Register(&testTool{name: "z_tool", desc: "Z tool"})
	tr.Register(&testTool{name: "a_tool", desc: "A tool"})
	tr.Register(&testTool{name: "m_tool", desc: "M tool"})

	defs := tr.Definitions(context.Background())
	if len(defs) != 3 {
		t.Fatalf("expected 3 definitions, got %d", len(defs))
	}

	// Verify alphabetical order
	expected := []string{"a_tool", "m_tool", "z_tool"}
	for i, d := range defs {
		if d.Name != expected[i] {
			t.Errorf("position %d: expected %s, got %s", i, expected[i], d.Name)
		}
	}
}

func TestDefinitions_Empty(t *testing.T) {
	tr := NewToolRegistry()
	defs := tr.Definitions(context.Background())
	if defs == nil {
		t.Error("Definitions should return empty slice, not nil")
	}
	if len(defs) != 0 {
		t.Errorf("expected 0 definitions, got %d", len(defs))
	}
}

func TestDatabaseQueryTool_Info(t *testing.T) {
	d := &DatabaseQueryTool{}
	info, err := d.Info(context.Background())
	if err != nil {
		t.Fatalf("Info error: %v", err)
	}
	if info.Name != "db_query" {
		t.Errorf("expected name 'db_query', got '%s'", info.Name)
	}
	if info.Desc == "" {
		t.Error("expected non-empty description")
	}
}

func TestDatabaseQueryTool_InvokableRun(t *testing.T) {
	d := &DatabaseQueryTool{}
	ctx := context.Background()

	args, _ := json.Marshal(map[string]string{"query": "SELECT * FROM users"})
	result, err := d.InvokableRun(ctx, string(args))
	if err != nil {
		t.Fatalf("InvokableRun error: %v", err)
	}
	if result == "" {
		t.Error("expected non-empty result")
	}
}

func TestDatabaseQueryTool_InvokableRun_InvalidJSON(t *testing.T) {
	d := &DatabaseQueryTool{}
	ctx := context.Background()

	_, err := d.InvokableRun(ctx, "not-valid-json")
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestDatabaseQueryTool_InvokableRun_MissingQuery(t *testing.T) {
	d := &DatabaseQueryTool{}
	ctx := context.Background()

	result, err := d.InvokableRun(ctx, `{}`)
	if err != nil {
		t.Fatalf("InvokableRun error: %v", err)
	}
	if result == "" {
		t.Error("expected non-empty result even with empty query")
	}
}

func TestWebSearchTool_InvokableRun_InvalidJSON(t *testing.T) {
	w := &WebSearchTool{}
	ctx := context.Background()

	_, err := w.InvokableRun(ctx, "bad-json")
	if err == nil {
		t.Error("expected error for invalid JSON in web search")
	}
}

func TestGet_AfterClearingRegistry(t *testing.T) {
	tr := NewToolRegistry()
	tr.Register(&testTool{name: "temp_tool", desc: "temporary"})

	tr = NewToolRegistry() // new registry = empty

	retrieved := tr.Get("temp_tool")
	if retrieved != nil {
		t.Error("new registry should not have old tools")
	}
}

// Verify testTool satisfies tool.InvokableTool interface
func TestTestTool_ImplementsInterface(t *testing.T) {
	tt := &testTool{name: "check", desc: "check"}
	var _ tool.InvokableTool = tt
	_ = tt // use the variable
}
