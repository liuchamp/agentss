package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"agentssv1/internal/agent"
	"agentssv1/internal/callbacks"
	"agentssv1/internal/llm"
	"agentssv1/internal/memory"
	"agentssv1/internal/tool"
	"agentssv1/internal/workflow"
	einocallbacks "github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

func main() {
	ctx := context.Background()

	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		fmt.Println("Warning: OPENAI_API_KEY not set")
		apiKey = "sk-example-key-for-demo"
	}

	chatModel, err := llm.NewChatModel(ctx, apiKey, "https://api.openai.com/v1", "gpt-4o")
	if err != nil {
		fmt.Printf("Failed to create LLM: %v\n", err)
		return
	}

	memoryStore := memory.NewInMemoryStore()
	toolRegistry := tool.NewToolRegistry()
	// Register built-in tools (DEMO stubs — replace with real implementations for production)
	toolRegistry.Register(&tool.WebSearchTool{})
	toolRegistry.Register(&tool.DatabaseQueryTool{})

	logHandler := callbacks.NewLogHandler()
	einocallbacks.AppendGlobalHandlers(logHandler)

	// Build the agent based on AGENT_TYPE env var
	agentType := os.Getenv("AGENT_TYPE")
	if agentType == "" {
		agentType = "graph" // default to Pregel Graph
	}

	var ag agent.Agent
	switch agentType {
	case "react":
		fmt.Println("Using hand-written ReAct agent (legacy)")
		ag = agent.NewReActAgent(chatModel, memoryStore, toolRegistry, 8)
	case "adk":
		fmt.Println("Using ADK agent")
		adkRunner, err := agent.NewADKAgent(ctx, chatModel, nil, "You are a helpful AI assistant. Use tools when needed to answer questions accurately.", 8)
		if err != nil {
			fmt.Printf("Failed to create ADK agent: %v\n", err)
			return
		}
		adkRunner.WithMemory(memoryStore, "")
		ag = agent.NewADKRunnerAdapter(adkRunner)
	case "graph":
		fallthrough
	default:
		fmt.Println("Using Pregel Graph agent (default)")
		graphAgent, err := agent.NewGraphAgent(ctx, chatModel, memoryStore, toolRegistry, 8)
		if err != nil {
			fmt.Printf("Failed to create Graph agent: %v\n", err)
			return
		}
		ag = graphAgent
	}

	r := createRouter(ag)

	// Register workflow routes (always available regardless of AGENT_TYPE)
	registerWorkflowRoutes(ctx, r, chatModel, toolRegistry)

	srv := &http.Server{
		Addr:    ":8080",
		Handler: r,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Printf("Server error: %v\n", err)
		}
	}()

	fmt.Println("Server started on :8080")

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	fmt.Println("Shutting down server...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		fmt.Printf("Server shutdown error: %v\n", err)
	}
}

type ChatRequest struct {
	Message   string `json:"message" binding:"required"`
	SessionID string `json:"session_id"`
}

type ChatResponse struct {
	Message string `json:"message"`
}

// createRouter builds the Gin router with all routes registered.
// Extracted for testability. Takes an Agent interface (not a concrete type).
func createRouter(ag agent.Agent) *gin.Engine {
	r := gin.Default()

	// Body size limit: 1MB for chat, 4MB for workflow (workflows carry JSON payloads)
	r.MaxMultipartMemory = 4 << 20 // 4 MB

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy"})
	})

	r.POST("/api/v1/chat", func(c *gin.Context) {
		var req ChatRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		sessionID := req.SessionID
		if sessionID == "" {
			sessionID = fmt.Sprintf("session-%d", time.Now().UnixNano())
		}

		// 30-second timeout per request
		ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
		defer cancel()

		response, err := ag.Run(ctx, sessionID, req.Message)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		c.JSON(http.StatusOK, ChatResponse{Message: response})
	})

	r.POST("/api/v1/chat/stream", func(c *gin.Context) {
		var req ChatRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		sessionID := req.SessionID
		if sessionID == "" {
			sessionID = fmt.Sprintf("session-%d", time.Now().UnixNano())
		}

		// 60-second timeout for streaming
		ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
		defer cancel()

		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")

		streamCh, err := ag.Stream(ctx, sessionID, req.Message)
		if err != nil {
			c.SSEvent("error", gin.H{"error": err.Error()})
			return
		}

		c.Stream(func(w io.Writer) bool {
			result, ok := <-streamCh
			if !ok {
				return false
			}
			if result.Err != nil {
				c.SSEvent("error", gin.H{"error": result.Err.Error()})
				return false
			}
			if result.Done {
				c.SSEvent("done", "[DONE]")
				return false
			}
			c.SSEvent("message", result.Content)
			return true
		})
	})

	return r
}

// registerWorkflowRoutes registers the workflow API endpoints.
// All workflows are initialized on startup and cached for fast invocation.
func registerWorkflowRoutes(ctx context.Context, r *gin.Engine, chatModel model.ToolCallingChatModel, reg *tool.ToolRegistry) {
	// Build workflow registry
	wfRegistry := workflow.NewRegistry()

	// Create checkpoint store for ADK workflows that support interrupt/resume
	checkpointStore := workflow.NewInMemoryCheckPointStore()

	// Report workflow (compose.Workflow) — no checkpoint needed (no ADK)
	if reportHandler, err := workflow.NewReportWorkflow(ctx, chatModel, &tool.WebSearchTool{}); err == nil {
		wfRegistry.Register("report", reportHandler)
		fmt.Println("  [workflow] report — ready")
	} else {
		fmt.Printf("  [workflow] report — init failed: %v\n", err)
	}

	// RAG workflow (compose.Workflow)
	mockRetriever := func(_ context.Context, query string) ([]*schema.Document, error) {
		results := map[string]string{
			"go":        "Go is a statically typed, compiled programming language by Google.",
			"eino":      "Eino is a Go AI application development framework by ByteDance.",
			"agent":     "An AI agent is a system that uses LLMs to reason and act.",
			"goroutine": "Goroutines are lightweight threads managed by the Go runtime.",
		}
		for keyword, content := range results {
			if strings.Contains(strings.ToLower(query), keyword) {
				return []*schema.Document{
					{Content: content, MetaData: map[string]any{"source": keyword}},
				}, nil
			}
		}
		return nil, nil
	}
	if ragHandler, err := workflow.NewRAGWorkflow(ctx, chatModel, mockRetriever); err == nil {
		wfRegistry.Register("rag", ragHandler)
		fmt.Println("  [workflow] rag — ready")
	} else {
		fmt.Printf("  [workflow] rag — init failed: %v\n", err)
	}

	// Writing workflow (ADK SequentialAgent) — with checkpoint store
	if writingHandler, err := workflow.NewWritingWorkflow(ctx, chatModel, nil, checkpointStore); err == nil {
		wfRegistry.Register("writing", writingHandler)
		fmt.Println("  [workflow] writing — ready (checkpoint enabled)")
	} else {
		fmt.Printf("  [workflow] writing — init failed: %v\n", err)
	}

	// Research workflow (ADK ParallelAgent) — with checkpoint store
	if researchHandler, err := workflow.NewResearchWorkflow(ctx, chatModel, nil, checkpointStore); err == nil {
		wfRegistry.Register("research", researchHandler)
		fmt.Println("  [workflow] research — ready (checkpoint enabled)")
	} else {
		fmt.Printf("  [workflow] research — init failed: %v\n", err)
	}

	// Refine workflow (ADK LoopAgent) — with checkpoint store
	if refineHandler, err := workflow.NewRefineWorkflow(ctx, chatModel, checkpointStore); err == nil {
		wfRegistry.Register("refine", refineHandler)
		fmt.Println("  [workflow] refine — ready")
	} else {
		fmt.Printf("  [workflow] refine — init failed: %v\n", err)
	}

	// Unified workflow endpoint: POST /api/v1/workflow/:type
	r.POST("/api/v1/workflow/:type", func(c *gin.Context) {
		wfType := c.Param("type")
		handler, ok := wfRegistry.Get(wfType)
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": fmt.Sprintf("unknown workflow type: %s (available: %v)", wfType, wfRegistry.Names()),
			})
			return
		}

		// Read raw JSON body — preserve for the handler
		body, err := c.GetRawData()
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read request body"})
			return
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), 120*time.Second)
		defer cancel()

		// If the body contains a session_id, extract and inject into context
		// for callback logging correlation.
		var reqMeta struct {
			SessionID string `json:"session_id"`
		}
		if err := json.Unmarshal(body, &reqMeta); err == nil && reqMeta.SessionID != "" {
			ctx = callbacks.WithSessionID(ctx, reqMeta.SessionID)
		}

		result, err := handler(ctx, body)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		c.Data(http.StatusOK, "application/json; charset=utf-8", result)
	})

	// List available workflows
	r.GET("/api/v1/workflow", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"workflows": wfRegistry.Names(),
		})
	})
}
