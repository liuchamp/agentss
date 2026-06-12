package agent

import (
	"context"
	"fmt"

	"agentssv1/internal/callbacks"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

type GraphAgentInput struct {
	UserInput    string
	SessionID    string
	SystemPrompt string
}

type AgentState struct {
	Messages            []*schema.Message
	RemainingIterations int
	SessionID           string
}

func NewReActGraph(ctx context.Context, cm model.ToolCallingChatModel, tools []tool.BaseTool, memory MemoryStore, maxSteps int) (compose.Runnable[*GraphAgentInput, *schema.Message], error) {
	toolsNode, err := compose.NewToolNode(ctx, &compose.ToolsNodeConfig{
		Tools: tools,
	})
	if err != nil {
		return nil, fmt.Errorf("create tools node: %w", err)
	}

	g := compose.NewGraph[*GraphAgentInput, *schema.Message](
		compose.WithGenLocalState(func(ctx context.Context) *AgentState {
			return &AgentState{}
		}),
	)

	initNode := compose.InvokableLambda(func(ctx context.Context, input *GraphAgentInput) ([]*schema.Message, error) {
		// Inject sessionID into context for callback logging
		ctx = callbacks.WithSessionID(ctx, input.SessionID)

		// Load existing history from memory store
		messages, err := memory.GetHistory(ctx, input.SessionID)
		if err != nil {
			return nil, fmt.Errorf("load history: %w", err)
		}

		if len(messages) == 0 {
			messages = []*schema.Message{
				schema.SystemMessage(input.SystemPrompt),
				schema.UserMessage(input.UserInput),
			}
		} else {
			messages = append(messages, schema.UserMessage(input.UserInput))
		}

		// Persist user input to memory
		if err := memory.AppendMessage(ctx, input.SessionID, schema.UserMessage(input.UserInput)); err != nil {
			return nil, fmt.Errorf("save user message: %w", err)
		}

		_ = compose.ProcessState[*AgentState](ctx, func(_ context.Context, st *AgentState) error {
			st.Messages = messages
			st.RemainingIterations = maxSteps
			st.SessionID = input.SessionID
			return nil
		})
		return messages, nil
	})

	err = g.AddLambdaNode("init", initNode)
	if err != nil {
		return nil, fmt.Errorf("add init node: %w", err)
	}

	err = g.AddChatModelNode("llm", cm,
		compose.WithStatePreHandler(func(ctx context.Context, input []*schema.Message, st *AgentState) ([]*schema.Message, error) {
			if st.RemainingIterations <= 0 {
				return nil, fmt.Errorf("max iterations (%d) exceeded", maxSteps)
			}
			st.RemainingIterations--
			return st.Messages, nil
		}),
		compose.WithStatePostHandler(func(ctx context.Context, output *schema.Message, st *AgentState) (*schema.Message, error) {
			st.Messages = append(st.Messages, output)
			// Persist assistant message to memory (only final answers, not intermediate tool calls)
			if len(output.ToolCalls) == 0 {
				if err := memory.AppendMessage(ctx, st.SessionID, schema.AssistantMessage(output.Content, nil)); err != nil {
					return nil, fmt.Errorf("save assistant message: %w", err)
				}
			}
			return output, nil
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("add chat model node: %w", err)
	}

	err = g.AddToolsNode("tools", toolsNode,
		compose.WithStatePostHandler(func(ctx context.Context, output []*schema.Message, st *AgentState) ([]*schema.Message, error) {
			st.Messages = append(st.Messages, output...)
			// Persist tool results to memory
			for _, msg := range output {
				if err := memory.AppendMessage(ctx, st.SessionID, msg); err != nil {
					return nil, fmt.Errorf("save tool message: %w", err)
				}
			}
			return output, nil
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("add tools node: %w", err)
	}

	outputNode := compose.InvokableLambda(func(ctx context.Context, msg *schema.Message) (*schema.Message, error) {
		if msg == nil {
			return nil, fmt.Errorf("no output from graph")
		}
		return msg, nil
	})

	err = g.AddLambdaNode("output", outputNode)
	if err != nil {
		return nil, fmt.Errorf("add output node: %w", err)
	}

	err = g.AddEdge(compose.START, "init")
	if err != nil {
		return nil, fmt.Errorf("add edge start->init: %w", err)
	}

	err = g.AddEdge("init", "llm")
	if err != nil {
		return nil, fmt.Errorf("add edge init->llm: %w", err)
	}

	toolCallBranch := compose.NewGraphBranch(func(ctx context.Context, msg *schema.Message) (string, error) {
		if len(msg.ToolCalls) > 0 {
			return "tools", nil
		}
		return "output", nil
	}, map[string]bool{"output": true, "tools": true})

	err = g.AddBranch("llm", toolCallBranch)
	if err != nil {
		return nil, fmt.Errorf("add branch: %w", err)
	}

	err = g.AddEdge("tools", "llm")
	if err != nil {
		return nil, fmt.Errorf("add edge tools->llm: %w", err)
	}

	err = g.AddEdge("output", compose.END)
	if err != nil {
		return nil, fmt.Errorf("add edge output->end: %w", err)
	}

	runnable, err := g.Compile(ctx)
	if err != nil {
		return nil, fmt.Errorf("compile graph: %w", err)
	}

	return runnable, nil
}
