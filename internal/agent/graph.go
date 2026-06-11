package agent

import (
	"context"
	"fmt"
	"io"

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
	Messages             []*schema.Message
	RemainingIterations  int
}

func NewReActGraph(ctx context.Context, cm model.ToolCallingChatModel, tools []tool.BaseTool, maxSteps int) (compose.Runnable[*GraphAgentInput, *schema.Message], error) {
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

	err = g.AddLambdaNode("init", compose.InvokableLambda(func(ctx context.Context, input *GraphAgentInput) ([]*schema.Message, error) {
		messages := []*schema.Message{
			schema.SystemMessage(input.SystemPrompt),
			schema.UserMessage(input.UserInput),
		}
		compose.ProcessState[*AgentState](ctx, func(_ context.Context, st *AgentState) error {
			st.Messages = messages
			st.RemainingIterations = maxSteps
			return nil
		})
		return messages, nil
	}))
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
	)
	if err != nil {
		return nil, fmt.Errorf("add chat model node: %w", err)
	}

	err = g.AddToolsNode("tools", toolsNode,
		compose.WithStatePreHandler(func(ctx context.Context, input []*schema.Message, st *AgentState) ([]*schema.Message, error) {
			return input, nil
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("add tools node: %w", err)
	}

	err = g.AddLambdaNode("output", compose.InvokableLambda(func(ctx context.Context, input []*schema.Message) (*schema.Message, error) {
		if len(input) == 0 {
			return nil, fmt.Errorf("no output from graph")
		}
		return input[len(input)-1], nil
	}))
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

	toolCallBranch := compose.NewStreamGraphBranch(func(ctx context.Context, sMsg *schema.StreamReader[*schema.Message]) (string, error) {
		defer sMsg.Close()
		for {
			chunk, err := sMsg.Recv()
			if err != nil {
				if err == io.EOF {
					return "output", nil
				}
				return "", err
			}
			if len(chunk.ToolCalls) > 0 {
				return "tools", nil
			}
		}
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