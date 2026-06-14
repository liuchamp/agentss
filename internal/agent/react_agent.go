package agent

import (
	"context"
	"fmt"

	"agentssv1/internal/callbacks"
	"agentssv1/internal/tool"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

type MemoryStore interface {
	GetHistory(ctx context.Context, sessionID string) ([]*schema.Message, error)
	AppendMessage(ctx context.Context, sessionID string, msg *schema.Message) error
}

// StreamResult represents a chunk of streamed output from ReActAgent.Stream.
type StreamResult struct {
	Content string // partial content (token / word)
	Done    bool   // true when streaming is complete
	Err     error  // non-nil on error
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
		llm:          llm,
		memory:       memory,
		registry:     registry,
		maxSteps:     maxSteps,
		systemPrompt: "You are a helpful AI assistant. Use tools when needed to answer questions accurately.",
	}
}

func (a *ReActAgent) Run(ctx context.Context, sessionID, userInput string) (string, error) {
	// Inject sessionID into context for callback logging
	ctx = callbacks.WithSessionID(ctx, sessionID)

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

	toolInfos := a.registry.Definitions(ctx)
	chatModel, err := a.llm.WithTools(toolInfos)
	if err != nil {
		return "", fmt.Errorf("bind tools: %w", err)
	}

	for step := 0; step < a.maxSteps; step++ {
		resp, err := chatModel.Generate(ctx, history)
		if err != nil {
			return "", fmt.Errorf("LLM call at step %d: %w", step, err)
		}
		if resp == nil {
			return "", fmt.Errorf("LLM returned nil response at step %d", step)
		}

		if len(resp.ToolCalls) == 0 {
			if err := a.memory.AppendMessage(ctx, sessionID, schema.AssistantMessage(resp.Content, nil)); err != nil {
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

// Stream runs the ReAct loop and streams the final response.
//
// Deprecated: Use GraphAgent or ADKRunner for true native streaming.
// This implementation uses a single ChatModel.Stream call per step (fixed from
// the earlier Generate+Stream double-call pattern) but still buffers tool-call
// steps synchronously. For zero-buffer streaming across tool calls, switch to
// the Pregel Graph implementation (NewGraphAgent / AGENT_TYPE=graph).
func (a *ReActAgent) Stream(ctx context.Context, sessionID, userInput string) (<-chan StreamResult, error) {
	// Inject sessionID into context for callback logging
	ctx = callbacks.WithSessionID(ctx, sessionID)

	ch := make(chan StreamResult)

	history, err := a.memory.GetHistory(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("load history: %w", err)
	}

	if len(history) == 0 {
		history = append(history, schema.SystemMessage(a.systemPrompt))
	}

	userMsg := schema.UserMessage(userInput)
	history = append(history, userMsg)
	if err := a.memory.AppendMessage(ctx, sessionID, userMsg); err != nil {
		return nil, fmt.Errorf("append user message: %w", err)
	}

	toolInfos := a.registry.Definitions(ctx)
	chatModel, err := a.llm.WithTools(toolInfos)
	if err != nil {
		return nil, fmt.Errorf("bind tools: %w", err)
	}

	go func() {
		defer close(ch)

		for step := 0; step < a.maxSteps; step++ {
			// Check context cancellation
			select {
			case <-ctx.Done():
				ch <- StreamResult{Err: ctx.Err()}
				return
			default:
			}

			// Use Stream directly instead of Generate+Stream (fixes double-LLM-call issue)
			streamReader, err := chatModel.Stream(ctx, history)
			if err != nil {
				ch <- StreamResult{Err: fmt.Errorf("LLM stream at step %d: %w", step, err)}
				return
			}

			var fullContent string
			var toolCalls []schema.ToolCall
			var streamedTokens []string

			// Accumulate streamed tokens while building the full response
		recvLoop:
			for {
				msg, err := streamReader.Recv()
				if err != nil {
					streamReader.Close()
					break recvLoop
				}
				if msg == nil {
					continue
				}
				fullContent += msg.Content
				streamedTokens = append(streamedTokens, msg.Content)
				if len(msg.ToolCalls) > 0 {
					toolCalls = append(toolCalls, msg.ToolCalls...)
				}
			}

			// No tool calls → stream the accumulated tokens to the client
			if len(toolCalls) == 0 {
				for _, tok := range streamedTokens {
					ch <- StreamResult{Content: tok}
				}
				if err := a.memory.AppendMessage(ctx, sessionID, schema.AssistantMessage(fullContent, nil)); err != nil {
					ch <- StreamResult{Err: fmt.Errorf("append final message: %w", err)}
					return
				}
				ch <- StreamResult{Done: true}
				return
			}

			// Tool calls — execute synchronously
			for _, tc := range toolCalls {
				t := a.registry.Get(tc.Function.Name)
				if t == nil {
					ch <- StreamResult{Err: fmt.Errorf("unknown tool: %s", tc.Function.Name)}
					return
				}

				toolResult, toolErr := t.InvokableRun(ctx, tc.Function.Arguments)
				if toolErr != nil {
					toolResult = fmt.Sprintf("Tool error: %v", toolErr)
				}

				assistantMsg := schema.AssistantMessage(fmt.Sprintf("[Calling tool: %s]", tc.Function.Name), []schema.ToolCall{tc})
				toolResultMsg := schema.ToolMessage(toolResult, tc.ID, schema.WithToolName(tc.Function.Name))

				history = append(history, assistantMsg, toolResultMsg)
				if err := a.memory.AppendMessage(ctx, sessionID, assistantMsg); err != nil {
					ch <- StreamResult{Err: fmt.Errorf("append tool call: %w", err)}
					return
				}
				if err := a.memory.AppendMessage(ctx, sessionID, toolResultMsg); err != nil {
					ch <- StreamResult{Err: fmt.Errorf("append tool result: %w", err)}
					return
				}
			}
		}

		ch <- StreamResult{Err: fmt.Errorf("max steps (%d) reached without final answer", a.maxSteps)}
	}()

	return ch, nil
}
