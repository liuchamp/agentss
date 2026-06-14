package callbacks

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/callbacks"
)

func TestWithSessionID_RoundTrip(t *testing.T) {
	ctx := context.Background()
	sid := "test-session-123"

	ctx = WithSessionID(ctx, sid)
	got := sessionIDFromContext(ctx)

	if got != sid {
		t.Errorf("sessionIDFromContext = %q, want %q", got, sid)
	}
}

func TestSessionIDFromContext_EmptyWhenNotSet(t *testing.T) {
	ctx := context.Background()

	got := sessionIDFromContext(ctx)
	if got != "" {
		t.Errorf("expected empty string, got %q", got)
	}
}

func TestSessionIDFromContext_WrongType(t *testing.T) {
	ctx := context.WithValue(context.Background(), sessionKey, 42)

	got := sessionIDFromContext(ctx)
	if got != "" {
		t.Errorf("expected empty string for non-string value, got %q", got)
	}
}

func TestNewLogHandler_Builds(t *testing.T) {
	h := NewLogHandler()
	if h == nil {
		t.Fatal("NewLogHandler() returned nil")
	}
}

func TestNewLogHandler_OnStartOnEndOnError(t *testing.T) {
	h := NewLogHandler()
	if h == nil {
		t.Fatal("NewLogHandler() returned nil")
	}

	ctx := WithSessionID(context.Background(), "session-test")
	info := &callbacks.RunInfo{Name: "test_run"}

	// OnStart should not panic
	_ = h.OnStart(ctx, info, nil)

	// OnEnd should not panic
	_ = h.OnEnd(ctx, info, nil)

	// OnError should not panic
	_ = h.OnError(ctx, info, nil)
}

func TestWithSessionID_ContextPropagation(t *testing.T) {
	// Verify that WithSessionID creates a derived context (original unchanged)
	ctx := context.Background()
	modified := WithSessionID(ctx, "session-a")

	if sessionIDFromContext(ctx) != "" {
		t.Error("original context should not be modified")
	}
	if sessionIDFromContext(modified) != "session-a" {
		t.Error("modified context should contain session ID")
	}
}
