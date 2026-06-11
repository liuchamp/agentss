package main

import (
    "context"
    "fmt"
    "net/http"
    "os"
    "os/signal"
    "syscall"
    "time"

    "github.com/gin-gonic/gin"
    "github.com/cloudwego/eino/components/model/openai"
    "github.com/cloudwego/eino/schema"
)

func main() {
    // Initialize Eino components
    apiKey := os.Getenv("OPENAI_API_KEY")
    if apiKey == "" {
        fmt.Println("Warning: OPENAI_API_KEY not set")
        apiKey = "sk-example-key-for-demo"
    }

    // Create OpenAI LLM client
    llm, err := openai.NewChatModel(context.Background(), &openai.ChatModelConfig{
        APIKey:  apiKey,
        Model:   "gpt-4o",
        BaseURL: "https://api.openai.com/v1",
    })
    if err != nil {
        fmt.Printf("Failed to create LLM client: %v\n", err)
        return
    }

    // Create Gin router
    r := gin.Default()

    // Health check endpoint
    r.GET("/health", func(c *gin.Context) {
        c.JSON(http.StatusOK, gin.H{"status": "healthy"})
    })

    // Chat endpoint
    r.POST("/api/v1/chat", func(c *gin.Context) {
        var req ChatRequest
        if err := c.ShouldBindJSON(&req); err != nil {
            c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
            return
        }

        // Create a simple agent run
        response, err := runAgent(llm, req.Message, req.SessionID)
        if err != nil {
            c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
            return
        }

        c.JSON(http.StatusOK, ChatResponse{Message: response})
    })

    // Start server
    srv := &http.Server{
        Addr:    ":8080",
        Handler: r,
    }

    go func() {
        if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
            fmt.Printf("Server error: %v\n", err)
        }
    }()

    // Wait for interrupt signal
    quit := make(chan os.Signal, 1)
    signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
    <-quit

    fmt.Println("Shutting down server...")
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
    if err := srv.Shutdown(ctx); err != nil {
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

func runAgent(llm interface{}, userInput, sessionID string) (string, error) {
    // Simple agent implementation
    messages := []*schema.Message{
        schema.SystemMessage("You are a helpful AI assistant. Be concise and accurate in your responses."),
        schema.UserMessage(userInput),
    }

    response, err := llm.(*openai.ChatModel).Generate(context.Background(), messages)
    if err != nil {
        return "", err
    }

    return response.Content, nil
}
