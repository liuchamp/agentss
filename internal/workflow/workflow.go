package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
)

// WorkflowHandler is a compiled, ready-to-invoke workflow that accepts
// JSON input and returns JSON output. The implementation may use either
// compose.Workflow or ADK Agent collaboration under the hood.
type WorkflowHandler func(ctx context.Context, input json.RawMessage) (json.RawMessage, error)

// Registry holds all registered workflow handlers.
type Registry struct {
	handlers map[string]WorkflowHandler
}

// NewRegistry creates an empty workflow registry.
func NewRegistry() *Registry {
	return &Registry{handlers: make(map[string]WorkflowHandler)}
}

// Register associates a name with a compiled WorkflowHandler.
// If the name is already registered it will be overwritten.
func (r *Registry) Register(name string, handler WorkflowHandler) {
	r.handlers[name] = handler
}

// Get returns the handler for the given workflow name.
func (r *Registry) Get(name string) (WorkflowHandler, bool) {
	h, ok := r.handlers[name]
	return h, ok
}

// Names returns a sorted list of registered workflow names.
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.handlers))
	for n := range r.handlers {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// ErrUnknownWorkflow is returned when Get is called for an unregistered name.
var ErrUnknownWorkflow = fmt.Errorf("unknown workflow")
