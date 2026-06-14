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

// ---------- Parallel Research Workflow (ADK ParallelAgent + SequentialAgent) ----------

// ResearchInput is the user's research question.
type ResearchInput struct {
	Question string `json:"question"`
}

// ResearchOutput is the consolidated answer from multiple parallel searches.
type ResearchOutput struct {
	Answer string `json:"answer"`
}

// NewResearchWorkflow builds an ADK workflow that:
//  1. Runs multiple search Agents in parallel (news + general web)
//  2. Feeds all results into a summary Agent that consolidates the answer
//
// The store parameter is an optional CheckPointStore for interrupt/resume.
// Pass nil to disable checkpointing.
func NewResearchWorkflow(
	ctx context.Context,
	cm model.ToolCallingChatModel,
	tools []tool.BaseTool,
	store compose.CheckPointStore,
) (WorkflowHandler, error) {
	// Agent 1: news search
	newsAgent, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Model:         cm,
		Instruction:   "你是新闻搜索助手。搜索关于用户问题的最新新闻信息。将结果保存到 SessionValues[\"news\"]。",
		ToolsConfig:   adk.ToolsConfig{ToolsNodeConfig: compose.ToolsNodeConfig{Tools: tools}},
		MaxIterations: 5,
	})
	if err != nil {
		return nil, fmt.Errorf("create news agent: %w", err)
	}

	// Agent 2: general knowledge search
	knowledgeAgent, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Model:         cm,
		Instruction:   "你是百科知识搜索助手。搜索关于用户问题的百科/科普信息。将结果保存到 SessionValues[\"knowledge\"]。",
		ToolsConfig:   adk.ToolsConfig{ToolsNodeConfig: compose.ToolsNodeConfig{Tools: tools}},
		MaxIterations: 5,
	})
	if err != nil {
		return nil, fmt.Errorf("create knowledge agent: %w", err)
	}

	// Parallel: both search agents run concurrently
	parallelAgent, err := adk.NewParallelAgent(ctx, &adk.ParallelAgentConfig{
		Name:      "parallel_search",
		SubAgents: []adk.Agent{newsAgent, knowledgeAgent},
	})
	if err != nil {
		return nil, fmt.Errorf("create parallel agent: %w", err)
	}

	// Summary agent: consolidates all parallel results
	summaryAgent, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Model:         cm,
		Instruction:   "你是信息汇总助手。综合 SessionValues 中所有搜索结果（news 和 knowledge），给出一个完整、有条理的回答。",
		MaxIterations: 5,
	})
	if err != nil {
		return nil, fmt.Errorf("create summary agent: %w", err)
	}

	// Sequential: parallel → summary
	fullAgent, err := adk.NewSequentialAgent(ctx, &adk.SequentialAgentConfig{
		Name:      "research",
		SubAgents: []adk.Agent{parallelAgent, summaryAgent},
	})
	if err != nil {
		return nil, fmt.Errorf("create sequential agent: %w", err)
	}

	return func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
		var req ResearchInput
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, fmt.Errorf("invalid research input: %w", err)
		}
		if strings.TrimSpace(req.Question) == "" {
			return nil, fmt.Errorf("question is required")
		}

		runner := adk.NewRunner(ctx, adk.RunnerConfig{
			Agent:           fullAgent,
			CheckPointStore: store,
		})

		iter := runner.Query(ctx, req.Question)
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
			return nil, fmt.Errorf("research workflow produced no output")
		}

		return json.Marshal(ResearchOutput{Answer: resultText})
	}, nil
}
