package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

type ToolRegistry struct {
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
	tr.tools[info.Name] = t
}

func (tr *ToolRegistry) Definitions(ctx context.Context) []*schema.ToolInfo {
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
	return tr.tools[name]
}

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
