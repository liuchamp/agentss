package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

// ---------- RAG Workflow (compose.Workflow) ----------

// RAGInput is the user query for the RAG workflow.
type RAGInput struct {
	Question string `json:"question"`
}

// RAGOutput is the generated answer with optional sources.
type RAGOutput struct {
	Answer  string   `json:"answer"`
	Sources []string `json:"sources,omitempty"`
}

type ragRewriteInput struct {
	Question string `json:"question"`
}

type ragRewriteOutput struct {
	Query string `json:"query"`
}

type ragRetrieveOutput struct {
	Documents []*schema.Document `json:"documents"`
}

type ragAnswerInput struct {
	Question  string             `json:"question"`
	Documents []*schema.Document `json:"documents"`
}

// Retriever is a function that maps a query string to documents.
// This is a simplified adapter to avoid coupling to the full compose.Runnable interface.
type Retriever func(ctx context.Context, query string) ([]*schema.Document, error)

// NewRAGWorkflow builds a compiled compose.Workflow that:
//  1. Rewrites the user question into an effective search query (LLM)
//  2. Retrieves relevant documents via a Retriever function
//  3. Generates the final answer grounded in those documents (ChatModel)
//
// The retriever parameter is a simple function callback. For production use
// with Eino's Retriever component, wrap it in a lambda inside the Workflow.
func NewRAGWorkflow(
	ctx context.Context,
	cm model.ToolCallingChatModel,
	retriever Retriever,
) (WorkflowHandler, error) {
	wf := compose.NewWorkflow[*RAGInput, *RAGOutput]()

	// Node 1: query rewrite
	rewriteNode := wf.AddLambdaNode("rewrite",
		compose.InvokableLambda(func(ctx context.Context, input *ragRewriteInput) (*ragRewriteOutput, error) {
			resp, err := cm.Generate(ctx, []*schema.Message{
				schema.SystemMessage("将用户的提问改写为适合搜索引擎的关键词查询。只输出关键词，不要解释。"),
				schema.UserMessage(input.Question),
			})
			if err != nil {
				return nil, fmt.Errorf("rewrite LLM call failed: %w", err)
			}
			return &ragRewriteOutput{Query: strings.TrimSpace(resp.Content)}, nil
		}),
	)
	rewriteNode.AddInput(compose.START, compose.MapFields("Question", "Question"))

	// Node 2: document retrieval (lambda wrapping the Retriever function)
	retrieveNode := wf.AddLambdaNode("retrieve",
		compose.InvokableLambda(func(ctx context.Context, input *ragRewriteOutput) (*ragRetrieveOutput, error) {
			docs, err := retriever(ctx, input.Query)
			if err != nil {
				return nil, fmt.Errorf("retrieve failed: %w", err)
			}
			return &ragRetrieveOutput{Documents: docs}, nil
		}),
	)
	retrieveNode.AddInput("rewrite", compose.MapFields("Query", "Query"))

	// Node 3: answer generation (needs both Question from START and Documents from retrieve)
	answerNode := wf.AddLambdaNode("answer",
		compose.InvokableLambda(func(ctx context.Context, input *ragAnswerInput) (*RAGOutput, error) {
			var sb strings.Builder
			for _, d := range input.Documents {
				sb.WriteString(d.Content)
				sb.WriteString("\n---\n")
			}
			contextStr := sb.String()

			resp, err := cm.Generate(ctx, []*schema.Message{
				schema.SystemMessage(fmt.Sprintf(
					"请基于以下参考资料回答问题。如果资料中找不到答案，请如实告知。\n参考资料：\n%s", contextStr)),
				schema.UserMessage(input.Question),
			})
			if err != nil {
				return nil, fmt.Errorf("answer LLM call failed: %w", err)
			}

			sources := make([]string, 0, len(input.Documents))
			for _, d := range input.Documents {
				if src, ok := d.MetaData["source"].(string); ok && src != "" {
					sources = append(sources, src)
				}
			}

			return &RAGOutput{Answer: resp.Content, Sources: sources}, nil
		}),
	)
	// Data flow: START.Question and retrieve.Documents → answer
	answerNode.AddInput(compose.START, compose.MapFields("Question", "Question"))
	answerNode.AddInput("retrieve", compose.MapFields("Documents", "Documents"))

	// Output
	wf.AddEnd("answer")

	compiled, err := wf.Compile(ctx)
	if err != nil {
		return nil, fmt.Errorf("compile rag workflow: %w", err)
	}

	return func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
		var req RAGInput
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, fmt.Errorf("invalid rag input: %w", err)
		}
		if strings.TrimSpace(req.Question) == "" {
			return nil, fmt.Errorf("question is required")
		}
		result, err := compiled.Invoke(ctx, &req)
		if err != nil {
			return nil, fmt.Errorf("rag workflow invoke: %w", err)
		}
		return json.Marshal(result)
	}, nil
}
