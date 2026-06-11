package agent

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"agentssv1/internal/tool"
)

type MemoryStore interface {
	GetHistory(ctx context.Context, sessionID string) ([]*schema.Message, error)
	AppendMessage(ctx context.Context, sessionID string, msg *schema.Message) error
}

type ReActAgent struct {
	llm          model.ToolCallingChatModel
	memory       MemoryStore
	registry     *tool.ToolRegistry
	maxSteps     int
	systemPrompt string
}

func NewReActAgent(llm model.ToolCallingChatModel, memory MemoryStore, registry *tool.ToolRegistry, maxSteps int) *ReActAgent {
	return &ReActAgent{
		llm:      llm,
		memory:   memory,
		registry: registry,
		maxSteps: maxSteps,
		systemPrompt: "You are a helpful AI assistant. Use tools when needed to answer questions accurately.",
	}
}

func (a *ReActAgent) Run(ctx context.Context, sessionID, userInput string) (string, error) {
	history, err := a.memory.GetHistory(ctx, sessionID)
	if err != nil {
		return "", fmt.Errorf("load history: %w", err)
	}

	if len(history) == 0 {
		history = append(history, schema.SystemMessage(a.systemPrompt))
	}

	userMsg := schema.UserMessage(userInput)
	history = append(history, userMsg)
	if err := a.memory.AppendMessage(ctx, sessionID, userMsg); err != nil {
		return "", fmt.Errorf("append user message: %w", err)
	}

	for step := 0; step < a.maxSteps; step++ {
		toolInfos := a.registry.Definitions(ctx)

		chatModel, err := a.llm.WithTools(toolInfos)
		if err != nil {
			return "", fmt.Errorf("bind tools at step %d: %w", step, err)
		}

		resp, err := chatModel.Generate(ctx, history)
		if err != nil {
			return "", fmt.Errorf("LLM call at step %d: %w", step, err)
		}
		if resp == nil {
			return "", fmt.Errorf("LLM returned nil response at step %d", step)
		}

		if len(resp.ToolCalls) == 0 {
			assistantMsg := schema.AssistantMessage(resp.Content, nil)
			history = append(history, assistantMsg)
			if err := a.memory.AppendMessage(ctx, sessionID, assistantMsg); err != nil {
				return "", fmt.Errorf("append final message: %w", err)
			}
			return resp.Content, nil
		}

		for _, tc := range resp.ToolCalls {
			t := a.registry.Get(tc.Function.Name)
			if t == nil {
				return "", fmt.Errorf("unknown tool: %s", tc.Function.Name)
			}

			toolResult, toolErr := t.InvokableRun(ctx, tc.Function.Arguments)
			if toolErr != nil {
				toolResult = fmt.Sprintf("Tool error: %v", toolErr)
			}

			assistantMsg := schema.AssistantMessage(fmt.Sprintf("[Calling tool: %s]", tc.Function.Name), []schema.ToolCall{tc})
			toolResultMsg := schema.ToolMessage(toolResult, tc.ID, schema.WithToolName(tc.Function.Name))

			history = append(history, assistantMsg, toolResultMsg)
			if err := a.memory.AppendMessage(ctx, sessionID, assistantMsg); err != nil {
				return "", fmt.Errorf("append tool call: %w", err)
			}
			if err := a.memory.AppendMessage(ctx, sessionID, toolResultMsg); err != nil {
				return "", fmt.Errorf("append tool result: %w", err)
			}
		}
	}

	return "", fmt.Errorf("max steps (%d) reached without final answer", a.maxSteps)
}
