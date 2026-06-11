package main

import (
    "context"
    "fmt"
    "log"

    "github.com/champ/workspace/gocode/agentssv1/internal/agent"
    "github.com/champ/workspace/gocode/agentssv1/internal/llm"
    "github.com/champ/workspace/gocode/agentssv1/internal/memory"
    "github.com/champ/workspace/gocode/agentssv1/internal/tool"
)

func main() {
    fmt.Println("=== Go AI Agent - Basic Example ===")

    // Initialize components
    llmClient := llm.NewClient("sk-example-key", "https://api.openai.com/v1", 3)
    memoryStore := memory.NewInMemoryStore()
    toolRegistry := tool.NewToolRegistry()

    // Register example tools
    toolRegistry.Register(&tool.WebSearchTool{apiKey: "example-key"})
    toolRegistry.Register(&tool.DatabaseQueryTool{dsn: "example-dsn"})

    // Create ReAct agent
    reactAgent := agent.NewReActAgent(llmClient, memoryStore, toolRegistry, 8)

    // Example conversations
    examples := []struct {
        sessionID string
        input     string
    }{
        {"session-001", "什么是 Go 语言？"},
        {"session-002", "帮我搜索一下今天的上海天气"},
        {"session-003", "查询用户表中所有用户"},
    }

    for i, example := range examples {
        fmt.Printf("\n--- 示例 %d ---\n", i+1)
        fmt.Printf("用户: %s\n", example.input)

        response, err := reactAgent.Run(context.Background(), example.sessionID, example.input)
        if err != nil {
            fmt.Printf("错误: %v\n", err)
            continue
        }

        fmt.Printf("助手: %s\n", response)
    }

    fmt.Println("\n=== 代理运行完成 ===")
}
