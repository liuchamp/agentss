package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"sync"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

type ToolRegistry struct {
	mu    sync.RWMutex
	tools map[string]tool.InvokableTool
}

func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{tools: make(map[string]tool.InvokableTool)}
}

func (tr *ToolRegistry) Register(t tool.InvokableTool) {
	info, err := t.Info(context.Background())
	if err != nil {
		log.Printf("ToolRegistry.Register: failed to get info for tool %T: %v", t, err)
		return
	}
	if info.Name == "" {
		log.Printf("ToolRegistry.Register: tool %T has empty name, skipping", t)
		return
	}
	tr.mu.Lock()
	defer tr.mu.Unlock()
	tr.tools[info.Name] = t
}

func (tr *ToolRegistry) Definitions(ctx context.Context) []*schema.ToolInfo {
	tr.mu.RLock()
	defer tr.mu.RUnlock()
	defs := make([]*schema.ToolInfo, 0, len(tr.tools))
	for _, t := range tr.tools {
		info, err := t.Info(ctx)
		if err == nil {
			defs = append(defs, info)
		}
	}
	// Sort by name for deterministic ordering
	sort.Slice(defs, func(i, j int) bool {
		return defs[i].Name < defs[j].Name
	})
	return defs
}

func (tr *ToolRegistry) Get(name string) tool.InvokableTool {
	tr.mu.RLock()
	defer tr.mu.RUnlock()
	return tr.tools[name]
}

// WebSearchTool is a demonstration stub that simulates web search results.
//
// DEMO ONLY: This tool returns a hard-coded placeholder message. For production
// use, replace the InvokableRun implementation with an actual web search API
// (e.g. SerpAPI, Bing Search, or web_fetch). The Info() schema remains valid.
type WebSearchTool struct {
}

func (t *WebSearchTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: "web_search",
		Desc: "Search the internet for current information. Use when user asks about recent events, current data, or you don't have specific knowledge.",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"query": {
				Desc:     "Search query, concise and specific",
				Type:     schema.String,
				Required: true,
			},
		}),
	}, nil
}

func (t *WebSearchTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	var params struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal([]byte(argumentsInJSON), &params); err != nil {
		return "", fmt.Errorf("invalid arguments: %w", err)
	}
	return fmt.Sprintf("Search results for '%s': [Example search result would appear here]", params.Query), nil
}

// DatabaseQueryTool is a demonstration stub that simulates SQL database queries.
//
// DEMO ONLY: This tool returns a hard-coded placeholder message. For production
// use, replace the InvokableRun implementation with an actual SQL driver
// (e.g. database/sql + PostgreSQL/MySQL). The Info() schema remains valid.
type DatabaseQueryTool struct {
}

func (t *DatabaseQueryTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: "db_query",
		Desc: "Execute SQL queries against a database. Use when user needs specific data from a database.",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"query": {
				Desc:     "SQL query to execute",
				Type:     schema.String,
				Required: true,
			},
		}),
	}, nil
}

func (t *DatabaseQueryTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	var params struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal([]byte(argumentsInJSON), &params); err != nil {
		return "", fmt.Errorf("invalid arguments: %w", err)
	}
	return fmt.Sprintf("Database query result for '%s': [Example result would appear here]", params.Query), nil
}
