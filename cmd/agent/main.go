package main

import (
	"context"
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

		response, err := reactAgent.Run(c.Request.Context(), sessionID, req.Message)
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

		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")

		c.Stream(func(w io.Writer) bool {
			response, err := reactAgent.Run(c.Request.Context(), sessionID, message)
			if err != nil {
				c.SSEvent("error", gin.H{"error": err.Error()})
				return false
			}
			// Stream the response word by word for SSE demo
			words := strings.Fields(response)
			for _, word := range words {
				select {
				case <-c.Request.Context().Done():
					return false
				default:
				}
				c.SSEvent("message", word)
				time.Sleep(50 * time.Millisecond)
			}
			c.SSEvent("done", "[DONE]")
			return false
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
	Message   string `json:"message"`
	SessionID string `json:"session_id"`
}

type ChatResponse struct {
	Message string `json:"message"`
}
