// Package workflow provides deterministic multi-step orchestration for AI agents.
//
// Two routes are available:
//   - compose.Workflow (DAG, field-level mapping, no cycles)
//   - ADK Agent collaboration (Sequential / Parallel / Loop)
//
// Each workflow is registered as a WorkflowHandler (json.RawMessage → json.RawMessage)
// so that the HTTP layer can invoke any workflow uniformly.
package workflow

// WorkflowType enumerates the available workflow names.
type WorkflowType string

const (
	WorkflowReport   WorkflowType = "report"
	WorkflowRAG      WorkflowType = "rag"
	WorkflowWriting  WorkflowType = "writing"
	WorkflowResearch WorkflowType = "research"
	WorkflowRefine   WorkflowType = "refine"
)

// ValidWorkflows returns all recognised workflow type names.
func ValidWorkflows() []WorkflowType {
	return []WorkflowType{
		WorkflowReport,
		WorkflowRAG,
		WorkflowWriting,
		WorkflowResearch,
		WorkflowRefine,
	}
}
