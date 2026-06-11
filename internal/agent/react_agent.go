package agent

import (
    "context"
    "encoding/json"
    "fmt"
    "strings"

    "github.com/cloudwego/eino/schema"
    "github.com/champ/workspace/gocode/agentssv1/internal/tool"
)

type LLMClient interface {
    Chat(ctx context.Context, messages []schema.Message, tools []tool.ToolDef) (*LLMResponse, error)
}

type MemoryStore interface {
    GetHistory(ctx context.Context, sessionID string) ([]schema.Message, error)
    AppendMessage(ctx context.Context, sessionID string, msg schema.Message) error
}

// LLMResponse represents the LLM response structure
// Note: This is a simplified version - in production you'd use proper types from your LLM client
// For demonstration, we'll use a simpler approach

type LLMResponse struct {
    Content  string     `json:"content,omitempty"`
    ToolCall *ToolCall  `json:"tool_call,omitempty"`
}

type ToolCall struct {
    Name      string          `json:"name"`
    Arguments json.RawMessage `json:"arguments"`
}

// ReActAgent implements the Reason + Act loop pattern
type ReActAgent struct {
    llm      LLMClient
    memory   MemoryStore
    registry *tool.ToolRegistry
    maxSteps int
}

func NewReActAgent(llm LLMClient, memory MemoryStore, registry *tool.ToolRegistry, maxSteps int) *ReActAgent {
    return &ReActAgent{
        llm:      llm,
        memory:   memory,
        registry: registry,
        maxSteps: maxSteps,
    }
}

func (a *ReActAgent) Run(ctx context.Context, sessionID, userInput string) (string, error) {
    // 1. Load conversation history from memory
    history, err := a.memory.GetHistory(ctx, sessionID)
    if err != nil {
        return "", fmt.Errorf("load history: %w", err)
    }

    // 2. Add user input to history
    userMsg := schema.UserMessage(userInput)
    history = append(history, userMsg)
    if err := a.memory.AppendMessage(ctx, sessionID, userMsg); err != nil {
        return "", fmt.Errorf("append user message: %w", err)
    }

    // 3. ReAct loop
    for step := 0; step < a.maxSteps; step++ {
        // Get tool definitions for this LLM call
        toolDefs := a.registry.Definitions()

        // Call LLM with current history and available tools
        resp, err := a.llm.Chat(ctx, history, toolDefs)
        if err != nil {
            return "", fmt.Errorf("LLM call at step %d: %w", step, err)
        }

        // 4a. If no tool call, return final answer
        if resp.ToolCall == nil {
            finalMsg := schema.AssistantMessage(resp.Content)
            if err := a.memory.AppendMessage(ctx, sessionID, finalMsg); err != nil {
                return "", fmt.Errorf("append final message: %w", err)
            }
            return resp.Content, nil
        }

        // 4b. Execute tool and add result to history
        toolName := resp.ToolCall.Name
        tool, ok := a.registry.tools[toolName]
        if !ok {
            return "", fmt.Errorf("unknown tool: %s", toolName)
        }

        toolResult, toolErr := tool.Execute(ctx, resp.ToolCall.Arguments)
        if toolErr != nil {
            toolResult = fmt.Sprintf("Tool error: %v", toolErr)
        }

        // Add tool call and result to history
        toolCallMsg := schema.AssistantMessage(fmt.Sprintf("[Calling tool: %s]", toolName))
        toolResultMsg := schema.ToolMessage(toolResult)
        history = append(history, toolCallMsg, toolResultMsg)

        // Store in memory
        if err := a.memory.AppendMessage(ctx, sessionID, schema.AssistantMessage(fmt.Sprintf("%s: %s", toolName, toolResult))); err != nil {
            return "", fmt.Errorf("append tool result: %w", err)
        }
    }

    return "", fmt.Errorf("max steps (%d) reached without final answer", a.maxSteps)
}
