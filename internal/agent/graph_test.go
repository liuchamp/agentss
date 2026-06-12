package agent

import (
	"context"
	"testing"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

type mockTool struct{}

func (m *mockTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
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

func (m *mockTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	return "mock result", nil
}

func TestNewReActGraph_Compiles(t *testing.T) {
	ctx := context.Background()

	cm, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		APIKey:  "sk-test",
		Model:   "gpt-4o",
		BaseURL: "https://api.openai.com/v1",
	})
	if err != nil {
		t.Skipf("cannot create chat model for test: %v (skipping)", err)
	}

	tools := []tool.BaseTool{&mockTool{}}

	runnable, err := NewReActGraph(ctx, cm, tools, 5)
	if err != nil {
		t.Fatalf("NewReActGraph failed: %v", err)
	}
	if runnable == nil {
		t.Fatal("expected non-nil runnable")
	}
}
