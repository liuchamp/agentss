package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"agentssv1/internal/agent"
	"agentssv1/internal/llm"
	"agentssv1/internal/memory"
	"agentssv1/internal/tool"
)

func main() {
	fmt.Println("=== Go AI Agent - Basic Example ===")

	ctx := context.Background()

	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		log.Fatal("OPENAI_API_KEY environment variable not set")
	}

	chatModel, err := llm.NewChatModel(ctx, apiKey, "https://api.openai.com/v1", "gpt-4o")
	if err != nil {
		log.Fatalf("Failed to create LLM client: %v", err)
	}

	memoryStore := memory.NewInMemoryStore()
	toolRegistry := tool.NewToolRegistry()

	toolRegistry.Register(&tool.WebSearchTool{})
	toolRegistry.Register(&tool.DatabaseQueryTool{})

	reactAgent := agent.NewReActAgent(chatModel, memoryStore, toolRegistry, 8)

	examples := []struct {
		sessionID string
		input     string
	}{
		{"session-001", "What is Go?"},
		{"session-002", "Search today's weather in Shanghai"},
		{"session-003", "Query all users in the users table"},
	}

	for i, example := range examples {
		fmt.Printf("\n--- Example %d ---\n", i+1)
		fmt.Printf("User: %s\n", example.input)

		response, err := reactAgent.Run(ctx, example.sessionID, example.input)
		if err != nil {
			fmt.Printf("Error: %v\n", err)
			continue
		}

		fmt.Printf("Assistant: %s\n", response)
	}

	fmt.Println("\n=== Agent Run Complete ===")
}
