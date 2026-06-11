package tool

import (
    "context"
    "encoding/json"
    "fmt"
)

type ToolDef struct {
    Name        string          `json:"name"`
    Description string          `json:"description"`
    Parameters  json.RawMessage `json:"parameters"`  // JSON Schema
}

type Tool interface {
    Definition() ToolDef
    Execute(ctx context.Context, args json.RawMessage) (string, error)
}

type ToolRegistry struct {
    tools map[string]Tool
}

func NewToolRegistry() *ToolRegistry {
    return &ToolRegistry{tools: make(map[string]Tool)}
}

func (tr *ToolRegistry) Register(t Tool) {
    tr.tools[t.Definition().Name] = t
}

func (tr *ToolRegistry) Definitions() []ToolDef {
    defs := make([]ToolDef, 0, len(tr.tools))
    for _, t := range tr.tools {
        defs = append(defs, t.Definition())
    }
    return defs
}

// --- Example Tools ---

// WebSearchTool implements web search functionality
type WebSearchTool struct {
    apiKey string
}

func (t *WebSearchTool) Definition() ToolDef {
    return ToolDef{
        Name:        "web_search",
        Description: "Search the internet for current information. Use when user asks about recent events, current data, or you don't have specific knowledge.",
        Parameters: json.RawMessage(`{
            "type": "object",
            "properties": {
                "query": {
                    "type": "string",
                    "description": "Search query, concise and specific"
                }
            },
            "required": ["query"]
        }`),
    }
}

func (t *WebSearchTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
    var params struct {
        Query string `json:"query"`
    }
    if err := json.Unmarshal(args, &params); err != nil {
        return "", fmt.Errorf("invalid arguments: %w", err)
    }
    // In production, this would call a real search API
    return fmt.Sprintf("Search results for '%s': [Example search result would appear here]", params.Query), nil
}

// DatabaseQueryTool implements database query functionality
type DatabaseQueryTool struct {
    dsn string
}

func (t *DatabaseQueryTool) Definition() ToolDef {
    return ToolDef{
        Name:        "db_query",
        Description: "Execute SQL queries against a database. Use when user needs specific data from a database.",
        Parameters: json.RawMessage(`{
            "type": "object",
            "properties": {
                "query": {
                    "type": "string",
                    "description": "SQL query to execute"
                }
            },
            "required": ["query"]
        }`),
    }
}

func (t *DatabaseQueryTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
    var params struct {
        Query string `json:"query"`
    }
    if err := json.Unmarshal(args, &params); err != nil {
        return "", fmt.Errorf("invalid arguments: %w", err)
    }
    // In production, this would connect to a real database
    return fmt.Sprintf("Database query result for '%s': [Example result would appear here]", params.Query), nil
}
