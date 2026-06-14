package agent

import (
	"context"
	"fmt"
	"io"
	"log"

	"agentssv1/internal/callbacks"
	localtool "agentssv1/internal/tool"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

// GraphAgent wraps a compiled Eino Pregel Graph and implements the Agent
// interface. It provides native streaming (no double LLM call) and proper
// State-based message management.
type GraphAgent struct {
	graph    compose.Runnable[*GraphAgentInput, *schema.Message]
	memory   MemoryStore
	registry *localtool.ToolRegistry
	maxSteps int
}

// NewGraphAgent creates a GraphAgent from the same building blocks as the
// hand-written ReActAgent. Internally it calls NewReActGraph and wraps the
// compiled Runnable into the Agent interface.
func NewGraphAgent(
	ctx context.Context,
	chatModel model.ToolCallingChatModel,
	mem MemoryStore,
	reg *localtool.ToolRegistry,
	maxSteps int,
) (*GraphAgent, error) {
	// Collect BaseTool slice from registry
	toolDefs := reg.Definitions(ctx)
	baseTools := make([]tool.BaseTool, 0, len(toolDefs))
	for _, info := range toolDefs {
		t := reg.Get(info.Name)
		if t != nil {
			baseTools = append(baseTools, t)
		}
	}

	// Bind tools to the chat model so it can generate tool calls
	boundChatModel, err := chatModel.WithTools(toolDefs)
	if err != nil {
		return nil, fmt.Errorf("bind tools to chat model: %w", err)
	}

	runnable, err := NewReActGraph(ctx, boundChatModel, baseTools, mem, maxSteps)
	if err != nil {
		return nil, fmt.Errorf("create graph: %w", err)
	}

	return &GraphAgent{
		graph:    runnable,
		memory:   mem,
		registry: reg,
		maxSteps: maxSteps,
	}, nil
}

// Run invokes the compiled graph with the given session context.
func (g *GraphAgent) Run(ctx context.Context, sessionID, userInput string) (string, error) {
	ctx = callbacks.WithSessionID(ctx, sessionID)

	// Determine the system prompt (we use a default; users can customise)
	systemPrompt := "You are a helpful AI assistant. Use tools when needed to answer questions accurately."

	input := &GraphAgentInput{
		UserInput:    userInput,
		SessionID:    sessionID,
		SystemPrompt: systemPrompt,
	}

	result, err := g.graph.Invoke(ctx, input)
	if err != nil {
		return "", fmt.Errorf("graph invoke: %w", err)
	}
	if result == nil {
		return "", fmt.Errorf("graph returned nil result")
	}
	return result.Content, nil
}

// Stream invokes the compiled graph with native streaming support.
// The Graph's native Stream API avoids the double-LLM-call problem in the
// hand-written ReActAgent.Stream().
func (g *GraphAgent) Stream(ctx context.Context, sessionID, userInput string) (<-chan StreamResult, error) {
	ctx = callbacks.WithSessionID(ctx, sessionID)

	ch := make(chan StreamResult)

	systemPrompt := "You are a helpful AI assistant. Use tools when needed to answer questions accurately."

	input := &GraphAgentInput{
		UserInput:    userInput,
		SessionID:    sessionID,
		SystemPrompt: systemPrompt,
	}

	streamReader, err := g.graph.Stream(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("graph stream: %w", err)
	}

	go func() {
		defer close(ch)
		defer streamReader.Close()

		for {
			msg, err := streamReader.Recv()
			if err != nil {
				if err == io.EOF {
					ch <- StreamResult{Done: true}
				} else {
					ch <- StreamResult{Err: fmt.Errorf("stream recv: %w", err)}
				}
				return
			}
			if msg == nil {
				continue
			}
			if msg.Content != "" {
				ch <- StreamResult{Content: msg.Content}
			}
		}
	}()

	return ch, nil
}

// compile-time interface check
var _ Agent = (*GraphAgent)(nil)

// EnsureGraphAgentNotUsedInProd is a safety check to ensure GraphAgent
// compiles correctly. It is called from init() to validate the interface
// contract.
func init() {
	var _ Agent = (*GraphAgent)(nil)
	log.Println("[graph_agent] GraphAgent compiled — implements Agent interface")
}
