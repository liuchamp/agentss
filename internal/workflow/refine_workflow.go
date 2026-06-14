package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"
)

// ---------- Refinement Workflow (ADK LoopAgent) ----------

// RefineInput is the initial draft or topic for iterative refinement.
type RefineInput struct {
	Content   string `json:"content"`
	MaxRounds int    `json:"max_rounds,omitempty"` // optional, defaults to 3
}

// RefineOutput is the final polished content.
type RefineOutput struct {
	Content string `json:"content"`
	Rounds  int    `json:"rounds"`
}

// NewRefineWorkflow builds an ADK LoopAgent-based workflow that:
//  1. Writer Agent produces/improves content
//  2. Reviewer Agent checks quality, returns [ACCEPT] or feedback
//  3. Loops up to MaxRounds times or until [ACCEPT]
//
// The store parameter is an optional CheckPointStore for interrupt/resume.
// Pass nil to disable checkpointing.
func NewRefineWorkflow(
	ctx context.Context,
	cm model.ToolCallingChatModel,
	store compose.CheckPointStore,
) (WorkflowHandler, error) {
	writer, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Model:         cm,
		Instruction:   "你负责撰写或修改文章内容。根据反馈不断改进。",
		MaxIterations: 5,
	})
	if err != nil {
		return nil, fmt.Errorf("create writer agent: %w", err)
	}

	reviewer, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Model:         cm,
		Instruction:   "你负责评审文章质量。如果质量已合格，第一行输出 [ACCEPT] 然后输出评审意见；否则给出具体的修改建议。",
		MaxIterations: 3,
	})
	if err != nil {
		return nil, fmt.Errorf("create reviewer agent: %w", err)
	}

	return func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
		var req RefineInput
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, fmt.Errorf("invalid refine input: %w", err)
		}
		if strings.TrimSpace(req.Content) == "" {
			return nil, fmt.Errorf("content is required")
		}
		if req.MaxRounds <= 0 {
			req.MaxRounds = 3
		}

		loopAgent, err := adk.NewLoopAgent(ctx, &adk.LoopAgentConfig{
			Name:          "refine",
			SubAgents:     []adk.Agent{writer, reviewer},
			MaxIterations: req.MaxRounds,
		})
		if err != nil {
			return nil, fmt.Errorf("create loop agent: %w", err)
		}

		runner := adk.NewRunner(ctx, adk.RunnerConfig{
			Agent:           loopAgent,
			CheckPointStore: store,
		})

		iter := runner.Query(ctx, req.Content)
		var resultText string
		rounds := 0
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
					rounds++
				}
			}
		}

		return json.Marshal(RefineOutput{
			Content: resultText,
			Rounds:  rounds,
		})
	}, nil
}
