package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
)

// ---------- Collaborative Writing Workflow (ADK SequentialAgent) ----------

// WritingInput is the topic for the collaborative writing workflow.
type WritingInput struct {
	Topic string `json:"topic"`
}

// WritingOutput contains the final article.
type WritingOutput struct {
	Article string `json:"article"`
}

// NewWritingWorkflow builds an ADK SequentialAgent-based workflow with three roles:
//  1. Researcher — searches and gathers information
//  2. Writer — composes the article
//  3. Editor — reviews and polishes the final output
//
// The store parameter is an optional CheckPointStore for interrupt/resume support.
// Pass nil to disable checkpointing.
func NewWritingWorkflow(
	ctx context.Context,
	cm model.ToolCallingChatModel,
	tools []tool.BaseTool,
	store compose.CheckPointStore,
) (WorkflowHandler, error) {
	researcher, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Model:         cm,
		Instruction:   "你是研究助手。搜索用户提出的主题相关信息，将研究结果输出到 SessionValues[\"research\"]。",
		ToolsConfig:   adk.ToolsConfig{ToolsNodeConfig: compose.ToolsNodeConfig{Tools: tools}},
		MaxIterations: 10,
	})
	if err != nil {
		return nil, fmt.Errorf("create researcher agent: %w", err)
	}

	writer, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Model:         cm,
		Instruction:   "你是专业写作者。从 SessionValues[\"research\"] 获取研究资料，撰写一篇结构清晰、内容丰富的文章。",
		MaxIterations: 10,
	})
	if err != nil {
		return nil, fmt.Errorf("create writer agent: %w", err)
	}

	editor, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Model:         cm,
		Instruction:   "你是编辑。检查文章的语法、逻辑和格式，输出最终润色后的版本。",
		MaxIterations: 5,
	})
	if err != nil {
		return nil, fmt.Errorf("create editor agent: %w", err)
	}

	sequentialAgent, err := adk.NewSequentialAgent(ctx, &adk.SequentialAgentConfig{
		Name:      "writing",
		SubAgents: []adk.Agent{researcher, writer, editor},
	})
	if err != nil {
		return nil, fmt.Errorf("create sequential agent: %w", err)
	}

	return func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
		var req WritingInput
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, fmt.Errorf("invalid writing input: %w", err)
		}
		if strings.TrimSpace(req.Topic) == "" {
			return nil, fmt.Errorf("topic is required")
		}

		runner := adk.NewRunner(ctx, adk.RunnerConfig{
			Agent:           sequentialAgent,
			CheckPointStore: store,
		})

		iter := runner.Query(ctx, req.Topic)
		var resultText string
		for {
			event, ok := iter.Next()
			if !ok {
				break
			}
			if event.Output != nil && event.Output.MessageOutput != nil &&
				event.Output.MessageOutput.Message != nil {
				msg := event.Output.MessageOutput.Message
				if msg.Content != "" {
					resultText = msg.Content
				}
			}
		}
		if resultText == "" {
			return nil, fmt.Errorf("writing workflow produced no output")
		}

		return json.Marshal(WritingOutput{Article: resultText})
	}, nil
}
