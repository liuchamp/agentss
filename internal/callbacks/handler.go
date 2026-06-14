package callbacks

import (
	"context"
	"fmt"
	"log"

	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components/model"
)

// contextKey is a private type for context keys to avoid collisions.
type contextKey string

const (
	sessionKey contextKey = "session_id"
)

// WithSessionID injects a session ID into the context for callback logging.
func WithSessionID(ctx context.Context, sessionID string) context.Context {
	return context.WithValue(ctx, sessionKey, sessionID)
}

// sessionIDFromContext extracts the session ID from context.
func sessionIDFromContext(ctx context.Context) string {
	if id, ok := ctx.Value(sessionKey).(string); ok {
		return id
	}
	return ""
}

func NewLogHandler() callbacks.Handler {
	return callbacks.NewHandlerBuilder().
		OnStartFn(func(ctx context.Context, info *callbacks.RunInfo, input callbacks.CallbackInput) context.Context {
			sid := sessionIDFromContext(ctx)
			name := ""
			if info != nil {
				name = info.Name
			}
			mi := model.ConvCallbackInput(input)
			if mi != nil {
				log.Printf("[sess=%s] [START] %s — %d messages, %d tools", sid, name, len(mi.Messages), len(mi.Tools))
			} else {
				log.Printf("[sess=%s] [START] %s", sid, name)
			}
			return ctx
		}).
		OnEndFn(func(ctx context.Context, info *callbacks.RunInfo, output callbacks.CallbackOutput) context.Context {
			sid := sessionIDFromContext(ctx)
			name := ""
			if info != nil {
				name = info.Name
			}
			mo := model.ConvCallbackOutput(output)
			if mo != nil {
				tokens := ""
				if mo.TokenUsage != nil {
					tokens = fmt.Sprintf(", tokens: %+v", mo.TokenUsage)
				}
				if mo.Message != nil {
					toolCalls := len(mo.Message.ToolCalls)
					log.Printf("[sess=%s] [END] %s — content_len=%d, tool_calls=%d%s", sid, name, len(mo.Message.Content), toolCalls, tokens)
				} else {
					log.Printf("[sess=%s] [END] %s%s", sid, name, tokens)
				}
			} else {
				log.Printf("[sess=%s] [END] %s", sid, name)
			}
			return ctx
		}).
		OnErrorFn(func(ctx context.Context, info *callbacks.RunInfo, err error) context.Context {
			sid := sessionIDFromContext(ctx)
			name := ""
			if info != nil {
				name = info.Name
			}
			log.Printf("[sess=%s] [ERROR] %s — %v", sid, name, err)
			return ctx
		}).
		Build()
}
