package workflow

import (
	"context"
	"encoding/json"
	"testing"
)

func TestRegistry_RegisterAndGet(t *testing.T) {
	r := NewRegistry()
	h := WorkflowHandler(func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
		return json.RawMessage(`"ok"`), nil
	})
	r.Register("test", h)

	got, ok := r.Get("test")
	if !ok {
		t.Fatal("expected to find 'test' workflow")
	}
	if got == nil {
		t.Fatal("expected non-nil handler")
	}
}

func TestRegistry_GetUnknown(t *testing.T) {
	r := NewRegistry()
	_, ok := r.Get("nonexistent")
	if ok {
		t.Error("expected false for unknown workflow")
	}
}

func TestRegistry_Names(t *testing.T) {
	r := NewRegistry()
	r.Register("b", WorkflowHandler(nil))
	r.Register("a", WorkflowHandler(nil))

	names := r.Names()
	if len(names) != 2 {
		t.Fatalf("expected 2 names, got %d", len(names))
	}
}

func TestValidWorkflows_AllPresent(t *testing.T) {
	wfs := ValidWorkflows()
	if len(wfs) != 5 {
		t.Errorf("expected 5 workflow types, got %d", len(wfs))
	}

	seen := make(map[WorkflowType]bool)
	for _, w := range wfs {
		seen[w] = true
	}
	if !seen[WorkflowReport] {
		t.Error("missing WorkflowReport")
	}
	if !seen[WorkflowRAG] {
		t.Error("missing WorkflowRAG")
	}
	if !seen[WorkflowWriting] {
		t.Error("missing WorkflowWriting")
	}
	if !seen[WorkflowResearch] {
		t.Error("missing WorkflowResearch")
	}
	if !seen[WorkflowRefine] {
		t.Error("missing WorkflowRefine")
	}
}

func TestRegistry_OverwritePreservesLast(t *testing.T) {
	r := NewRegistry()
	h1 := WorkflowHandler(func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
		return json.RawMessage(`"first"`), nil
	})
	h2 := WorkflowHandler(func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
		return json.RawMessage(`"second"`), nil
	})
	r.Register("key", h1)
	r.Register("key", h2)

	got, _ := r.Get("key")
	out, _ := got(nil, nil)
	if string(out) != `"second"` {
		t.Errorf("expected 'second', got %s", string(out))
	}
}
