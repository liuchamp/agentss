package agent

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/components/tool"
)

func TestNewReActGraph_Compiles(t *testing.T) {
	ctx := context.Background()

	cm := &mockChatModel{}
	tools := []tool.BaseTool{&MockTool{}}
	memory := newMockMemory()

	runnable, err := NewReActGraph(ctx, cm, tools, memory, 5)
	if err != nil {
		t.Fatalf("NewReActGraph failed: %v", err)
	}
	if runnable == nil {
		t.Fatal("expected non-nil runnable")
	}
}
