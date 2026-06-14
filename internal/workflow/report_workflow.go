package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

// ---------- Report Workflow (compose.Workflow) ----------

// ReportInput is the user-facing request for the report generation workflow.
type ReportInput struct {
	Topic string `json:"topic"`
}

// ReportOutput is the final result of the report workflow.
type ReportOutput struct {
	Report string `json:"report"`
}

type reportSearchInput struct {
	Topic string `json:"topic"`
}

type reportSearchOutput struct {
	Results string `json:"results"`
}

type reportAnalysisOutput struct {
	Summary string `json:"summary"`
}

// NewReportWorkflow builds a compiled compose.Workflow that:
//  1. Searches the web for the topic
//  2. Analyses the results with a ChatModel
//  3. Generates a final report with a ChatModel
//
// The workflow uses field-level mapping so each node keeps its own type.
func NewReportWorkflow(ctx context.Context, cm model.ToolCallingChatModel, searchTool tool.InvokableTool) (WorkflowHandler, error) {
	wf := compose.NewWorkflow[*ReportInput, *ReportOutput]()

	// Node 1: search
	searchNode := wf.AddLambdaNode("search",
		compose.InvokableLambda(func(ctx context.Context, input *reportSearchInput) (*reportSearchOutput, error) {
			args, err := json.Marshal(map[string]string{"query": input.Topic})
			if err != nil {
				return nil, fmt.Errorf("marshal search args: %w", err)
			}
			raw, err := searchTool.InvokableRun(ctx, string(args))
			if err != nil {
				return nil, fmt.Errorf("search failed: %w", err)
			}
			return &reportSearchOutput{Results: raw}, nil
		}),
	)
	// Map START.Topic → search.Topic
	searchNode.AddInput(compose.START, compose.MapFields("Topic", "Topic"))

	// Node 2: analysis
	analysisNode := wf.AddLambdaNode("analysis",
		compose.InvokableLambda(func(_ context.Context, input *reportSearchOutput) (*reportAnalysisOutput, error) {
			resp, err := cm.Generate(ctx, []*schema.Message{
				schema.SystemMessage("你是一个数据分析师。分析以下搜索结果并给出简洁的总结。"),
				schema.UserMessage(input.Results),
			})
			if err != nil {
				return nil, fmt.Errorf("analysis LLM call failed: %w", err)
			}
			return &reportAnalysisOutput{Summary: resp.Content}, nil
		}),
	)
	// Map search.Results → analysis.Results
	analysisNode.AddInput("search", compose.MapFields("Results", "Results"))

	// Node 3: report
	reportNode := wf.AddLambdaNode("report",
		compose.InvokableLambda(func(_ context.Context, input *reportAnalysisOutput) (*ReportOutput, error) {
			resp, err := cm.Generate(ctx, []*schema.Message{
				schema.SystemMessage("你是一个专业报告撰写者。根据以下分析摘要生成一份结构化的报告。"),
				schema.UserMessage(fmt.Sprintf("分析摘要：\n%s", input.Summary)),
			})
			if err != nil {
				return nil, fmt.Errorf("report LLM call failed: %w", err)
			}
			return &ReportOutput{Report: resp.Content}, nil
		}),
	)
	reportNode.AddInput("analysis", compose.MapFields("Summary", "Summary"))

	// Output: report node's output → workflow's output
	wf.AddEnd("report")

	compiled, err := wf.Compile(ctx)
	if err != nil {
		return nil, fmt.Errorf("compile report workflow: %w", err)
	}

	return func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
		var req ReportInput
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, fmt.Errorf("invalid report input: %w", err)
		}
		if strings.TrimSpace(req.Topic) == "" {
			return nil, fmt.Errorf("topic is required")
		}
		result, err := compiled.Invoke(ctx, &req)
		if err != nil {
			return nil, fmt.Errorf("report workflow invoke: %w", err)
		}
		return json.Marshal(result)
	}, nil
}
