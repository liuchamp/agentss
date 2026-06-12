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
	runner   *adk.Runner
	memory   MemoryStore
	session  string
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

	// Load history from memory store
	if r.memory != nil && r.session != "" {
		history, err := r.memory.GetHistory(ctx, r.session)
		if err != nil {
			return "", fmt.Errorf("load history: %w", err)
		}
		// If history exists, inject it into the ADK runner's context
		if len(history) > 0 {
			ctx = context.WithValue(ctx, adkHistoryKey{}, history)
		}
		// Save user message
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
			// Persist assistant messages to memory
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

// adkHistoryKey is a context key for injecting conversation history into ADK.
type adkHistoryKey struct{}
