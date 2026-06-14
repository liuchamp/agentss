package agent

import (
	"context"
	"fmt"

	"agentssv1/internal/callbacks"
	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

// ADKRunner wraps an ADK Runner with a MemoryStore for session persistence.
type ADKRunner struct {
	runner  *adk.Runner
	memory  MemoryStore
	session string
}

// ensure ADKRunnerAdapter implements Agent
var _ Agent = (*ADKRunnerAdapter)(nil)

// ADKRunnerAdapter adapts ADKRunner to the Agent interface by embedding
// the session ID management needed for multi-turn conversations.
type ADKRunnerAdapter struct {
	inner *ADKRunner
}

// NewADKRunnerAdapter creates an Agent-compatible wrapper around ADKRunner.
func NewADKRunnerAdapter(inner *ADKRunner) *ADKRunnerAdapter {
	return &ADKRunnerAdapter{inner: inner}
}

// Run implements agent.Agent.Run by delegating to ADKRunner.Run with the
// session ID pre-configured via WithMemory.
func (a *ADKRunnerAdapter) Run(ctx context.Context, sessionID, userInput string) (string, error) {
	ctx = callbacks.WithSessionID(ctx, sessionID)
	a.inner.WithMemory(a.inner.memory, sessionID)
	return a.inner.Run(ctx, userInput)
}

// Stream implements agent.Agent.Stream. ADKRunner does not natively support
// the StreamResult channel pattern; it streams via Runner.Query iterator.
// This implementation wraps Query to produce StreamResult-compatible output.
func (a *ADKRunnerAdapter) Stream(ctx context.Context, sessionID, userInput string) (<-chan StreamResult, error) {
	ctx = callbacks.WithSessionID(ctx, sessionID)
	a.inner.WithMemory(a.inner.memory, sessionID)

	ch := make(chan StreamResult)

	go func() {
		defer close(ch)

		iter := a.inner.runner.Query(ctx, userInput)
		for {
			event, ok := iter.Next()
			if !ok {
				ch <- StreamResult{Done: true}
				return
			}
			if event.Output != nil && event.Output.MessageOutput != nil && event.Output.MessageOutput.Message != nil {
				msg := event.Output.MessageOutput.Message
				if msg.Content != "" {
					ch <- StreamResult{Content: msg.Content}
				}
			}
		}
	}()

	return ch, nil
}

func NewADKAgent(ctx context.Context, cm model.BaseModel[*schema.Message], tools []tool.BaseTool, systemPrompt string, maxIterations int) (*ADKRunner, error) {
	tc := adk.ToolsConfig{}
	if len(tools) > 0 {
		tc.ToolsNodeConfig = compose.ToolsNodeConfig{
			Tools: tools,
		}
	}

	chatModelAgent, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Model:         cm,
		Instruction:   systemPrompt,
		ToolsConfig:   tc,
		MaxIterations: maxIterations,
	})
	if err != nil {
		return nil, fmt.Errorf("create chat model agent: %w", err)
	}

	runner := adk.NewRunner(ctx, adk.RunnerConfig{
		Agent: chatModelAgent,
	})

	return &ADKRunner{runner: runner}, nil
}

// WithMemory attaches a MemoryStore and session ID for conversation persistence.
// The memory store is used to save/load messages across sessions via explicit
// Load/Save calls before/after ADK runner execution, rather than injecting
// history via context values (the previous adkHistoryKey approach — removed).
func (r *ADKRunner) WithMemory(memory MemoryStore, sessionID string) *ADKRunner {
	r.memory = memory
	r.session = sessionID
	return r
}

func (r *ADKRunner) Run(ctx context.Context, input string) (string, error) {
	// Inject sessionID into context for callback logging
	if r.session != "" {
		ctx = callbacks.WithSessionID(ctx, r.session)
	}

	// Load history from memory store.
	// NOTE: ADK manages its own internal state via ChatModelAgentConfig.
	// The external MemoryStore is used as an audit log / external persistence layer.
	// History messages are NOT automatically injected into the ADK model's
	// conversation context. Multi-turn memory requires explicit history injection
	// into the agent config or input prompt.
	if r.memory != nil && r.session != "" {
		_, err := r.memory.GetHistory(ctx, r.session)
		if err != nil {
			return "", fmt.Errorf("load history: %w", err)
		}
		// Save user message to external store
		if err := r.memory.AppendMessage(ctx, r.session, schema.UserMessage(input)); err != nil {
			return "", fmt.Errorf("save user message: %w", err)
		}
	}

	iter := r.runner.Query(ctx, input)
	var result string
	for {
		event, ok := iter.Next()
		if !ok {
			break
		}
		if event.Output != nil && event.Output.MessageOutput != nil && event.Output.MessageOutput.Message != nil {
			msg := event.Output.MessageOutput.Message
			if content := msg.Content; content != "" {
				result = content
			}
			// Persist assistant messages to external store
			if r.memory != nil && r.session != "" && msg.Role == schema.Assistant {
				if len(msg.ToolCalls) == 0 {
					_ = r.memory.AppendMessage(ctx, r.session, schema.AssistantMessage(msg.Content, nil))
				}
			}
		}
		_ = event // consume event
	}
	if result == "" {
		return "", fmt.Errorf("no response from agent")
	}
	return result, nil
}
