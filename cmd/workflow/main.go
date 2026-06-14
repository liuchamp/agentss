package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"

	"agentssv1/internal/llm"
	"agentssv1/internal/tool"
	"agentssv1/internal/workflow"
	"github.com/cloudwego/eino/schema"
)

func main() {
	fmt.Println("=== agentssv1 Workflow Examples ===")

	ctx := context.Background()

	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		log.Fatal("OPENAI_API_KEY environment variable not set")
	}

	chatModel, err := llm.NewChatModel(ctx, apiKey, "https://api.openai.com/v1", "gpt-4o")
	if err != nil {
		log.Fatalf("Failed to create LLM: %v", err)
	}

	toolRegistry := tool.NewToolRegistry()
	toolRegistry.Register(&tool.WebSearchTool{})
	toolRegistry.Register(&tool.DatabaseQueryTool{})

	// ---------- 1. Report Workflow (compose.Workflow) ----------
	fmt.Println("\n--- 1. Report Workflow (compose.Workflow) ---")
	reportHandler, err := workflow.NewReportWorkflow(ctx, chatModel, &tool.WebSearchTool{})
	if err != nil {
		log.Printf("  Report workflow init failed: %v", err)
	} else {
		out, err := reportHandler(ctx, json.RawMessage(`{"topic":"Go concurrency"}`))
		if err != nil {
			log.Printf("  Report workflow error: %v", err)
		} else {
			var r workflow.ReportOutput
			json.Unmarshal(out, &r)
			fmt.Printf("  Report: %s...\n", truncate(r.Report, 100))
		}
	}

	// ---------- 2. RAG Workflow (compose.Workflow) ----------
	fmt.Println("\n--- 2. RAG Workflow (compose.Workflow) ---")
	mockRetriever := func(_ context.Context, query string) ([]*schema.Document, error) {
		results := map[string]string{
			"go":        "Go is a statically typed, compiled programming language by Google.",
			"goroutine": "Goroutines are lightweight threads managed by the Go runtime.",
		}
		for keyword, content := range results {
			if contains(query, keyword) {
				return []*schema.Document{
					{Content: content, MetaData: map[string]any{"source": keyword}},
				}, nil
			}
		}
		return []*schema.Document{{Content: "No relevant documents found."}}, nil
	}
	ragHandler, err := workflow.NewRAGWorkflow(ctx, chatModel, mockRetriever)
	if err != nil {
		log.Printf("  RAG workflow init failed: %v", err)
	} else {
		out, err := ragHandler(ctx, json.RawMessage(`{"question":"What is Go goroutine?"}`))
		if err != nil {
			log.Printf("  RAG workflow error: %v", err)
		} else {
			var r workflow.RAGOutput
			json.Unmarshal(out, &r)
			fmt.Printf("  Answer: %s\n", truncate(r.Answer, 100))
		}
	}

	// ---------- 3. Writing Workflow (ADK SequentialAgent) ----------
	fmt.Println("\n--- 3. Collaborative Writing Workflow (ADK SequentialAgent) ---")
	writingHandler, err := workflow.NewWritingWorkflow(ctx, chatModel, nil, nil)
	if err != nil {
		log.Printf("  Writing workflow init failed: %v", err)
	} else {
		out, err := writingHandler(ctx, json.RawMessage(`{"topic":"Go best practices"}`))
		if err != nil {
			log.Printf("  Writing workflow error: %v", err)
		} else {
			var r workflow.WritingOutput
			json.Unmarshal(out, &r)
			fmt.Printf("  Article: %s...\n", truncate(r.Article, 100))
		}
	}

	// ---------- 4. Research Workflow (ADK ParallelAgent) ----------
	fmt.Println("\n--- 4. Parallel Research Workflow (ADK ParallelAgent) ---")
	researchHandler, err := workflow.NewResearchWorkflow(ctx, chatModel, nil, nil)
	if err != nil {
		log.Printf("  Research workflow init failed: %v", err)
	} else {
		out, err := researchHandler(ctx, json.RawMessage(`{"question":"What is Eino framework?"}`))
		if err != nil {
			log.Printf("  Research workflow error: %v", err)
		} else {
			var r workflow.ResearchOutput
			json.Unmarshal(out, &r)
			fmt.Printf("  Answer: %s...\n", truncate(r.Answer, 100))
		}
	}

	// ---------- 5. Refine Workflow (ADK LoopAgent) ----------
	fmt.Println("\n--- 5. Refinement Workflow (ADK LoopAgent) ---")
	refineHandler, err := workflow.NewRefineWorkflow(ctx, chatModel, nil)
	if err != nil {
		log.Printf("  Refine workflow init failed: %v", err)
	} else {
		out, err := refineHandler(ctx, json.RawMessage(`{"content":"Go is a language.","max_rounds":2}`))
		if err != nil {
			log.Printf("  Refine workflow error: %v", err)
		} else {
			var r workflow.RefineOutput
			json.Unmarshal(out, &r)
			fmt.Printf("  Content: %s... (rounds=%d)\n", truncate(r.Content, 100), r.Rounds)
		}
	}

	fmt.Println("\n=== All workflow examples attempted ===")
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "..."
}

func contains(s, substr string) bool {
	if len(s) < len(substr) {
		return false
	}
	for i := 0; i <= len(s)-len(substr); i++ {
		match := true
		for j := 0; j < len(substr); j++ {
			lowerS := s[i+j]
			if lowerS >= 'A' && lowerS <= 'Z' {
				lowerS += 32
			}
			lowerSub := substr[j]
			if lowerSub >= 'A' && lowerSub <= 'Z' {
				lowerSub += 32
			}
			if lowerS != lowerSub {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}
