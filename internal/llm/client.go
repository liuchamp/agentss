package llm

import (
    "bytes"
    "context"
    "encoding/json"
    "fmt"
    "io"
    "math"
    "net/http"
    "time"
)

type Client struct {
    apiKey     string
    baseURL    string
    httpClient *http.Client
    maxRetries int
}

type Message struct {
    Role    string `json:"role"`
    Content string `json:"content"`
}

type ChatRequest struct {
    Model    string    `json:"model"`
    Messages []Message `json:"messages"`
    Stream   bool      `json:"stream"`
}

type StreamChunk struct {
    Choices []struct {
        Delta struct {
            Content string `json:"content"`
        } `json:"delta"`
        FinishReason string `json:"finish_reason"`
    } `json:"choices"`
    Usage *struct {
        PromptTokens     int `json:"prompt_tokens"`
        CompletionTokens int `json:"completion_tokens"`
    } `json:"usage"`
}

type ChatResponse struct {
    Choices []struct {
        Message struct {
            Role    string `json:"role"`
            Content string `json:"content"`
        } `json:"message"`
        FinishReason string `json:"finish_reason"`
    } `json:"choices"`
    Usage struct {
        PromptTokens     int `json:"prompt_tokens"`
        CompletionTokens int `json:"completion_tokens"`
    } `json:"usage"`
}

func NewClient(apiKey, baseURL string, maxRetries int) *Client {
    return &Client{
        apiKey:     apiKey,
        baseURL:    baseURL,
        httpClient: &http.Client{Timeout: 60 * time.Second},
        maxRetries: maxRetries,
    }
}

func (c *Client) Chat(ctx context.Context, messages []Message) (*ChatResponse, error) {
    for attempt := 0; attempt <= c.maxRetries; attempt++ {
        if attempt > 0 {
            backoff := time.Duration(math.Pow(2, float64(attempt-1))) * time.Second
            select {
            case <-ctx.Done():
                return nil, ctx.Err()
            case <-time.After(backoff):
            }
        }

        resp, err := c.doChat(ctx, messages)
        if err == nil {
            return resp, nil
        }
        if isClientError(err) {
            return nil, err
        }
    }
    return nil, fmt.Errorf("max retries exceeded")
}

func (c *Client) doChat(ctx context.Context, messages []Message) (*ChatResponse, error) {
    body, _ := json.Marshal(ChatRequest{
        Model:    "gpt-4o",
        Messages: messages,
        Stream:   false,
    })

    req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/chat/completions", bytes.NewReader(body))
    if err != nil {
        return nil, err
    }
    req.Header.Set("Authorization", "Bearer "+c.apiKey)
    req.Header.Set("Content-Type", "application/json")

    resp, err := c.httpClient.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        return nil, fmt.Errorf("API error: %d", resp.StatusCode)
    }

    var chatResp ChatResponse
    if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
        return nil, err
    }

    return &chatResp, nil
}

func isClientError(err error) bool {
    return err != nil && (bytes.Contains([]byte(err.Error()), []byte("400")) ||
        bytes.Contains([]byte(err.Error()), []byte("401")) ||
        bytes.Contains([]byte(err.Error()), []byte("403")))
}
