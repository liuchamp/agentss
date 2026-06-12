package agent

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

func NewADKAgent(ctx context.Context, cm model.BaseModel[*schema.Message], tools []tool.BaseTool, systemPrompt string, maxIterations int) (*adk.Runner, error) {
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

	return runner, nil
}

func RunADKAgent(ctx context.Context, runner *adk.Runner, input string) (string, error) {
	iter := runner.Query(ctx, input)
	var result string
	for {
		event, ok := iter.Next()
		if !ok {
			break
		}
		if event.Output != nil && event.Output.MessageOutput != nil && event.Output.MessageOutput.Message != nil {
			if content := event.Output.MessageOutput.Message.Content; content != "" {
				result = content
			}
		}
	}
	if result == "" {
		return "", fmt.Errorf("no response from agent")
	}
	return result, nil
}
