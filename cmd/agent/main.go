package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"agentssv1/internal/agent"
	"agentssv1/internal/callbacks"
	"agentssv1/internal/llm"
	"agentssv1/internal/memory"
	"agentssv1/internal/tool"
	einocallbacks "github.com/cloudwego/eino/callbacks"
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
	reactAgent := agent.NewReActAgent(chatModel, memoryStore, toolRegistry, 8)

	logHandler := callbacks.NewLogHandler()
	einocallbacks.AppendGlobalHandlers(logHandler)

	r := gin.Default()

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

		response, err := reactAgent.Run(ctx, sessionID, req.Message)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		c.JSON(http.StatusOK, ChatResponse{Message: response})
	})

	r.GET("/api/v1/chat/stream", func(c *gin.Context) {
		sessionID := c.Query("session_id")
		message := c.Query("message")
		if message == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "message is required"})
			return
		}
		if sessionID == "" {
			sessionID = fmt.Sprintf("session-%d", time.Now().UnixNano())
		}

		// 60-second timeout for streaming requests
		ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
		defer cancel()

		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")

		streamCh, err := reactAgent.Stream(ctx, sessionID, message)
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
