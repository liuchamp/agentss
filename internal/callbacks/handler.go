package callbacks

import (
	"context"
	"fmt"
	"log"

	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components/model"
)

func NewLogHandler() callbacks.Handler {
	return callbacks.NewHandlerBuilder().
		OnStartFn(func(ctx context.Context, info *callbacks.RunInfo, input callbacks.CallbackInput) context.Context {
			mi := model.ConvCallbackInput(input)
			if mi != nil {
				log.Printf("[START] %s — %d messages, %d tools", info.Name, len(mi.Messages), len(mi.Tools))
			} else {
				log.Printf("[START] %s", info.Name)
			}
			return ctx
		}).
		OnEndFn(func(ctx context.Context, info *callbacks.RunInfo, output callbacks.CallbackOutput) context.Context {
			mo := model.ConvCallbackOutput(output)
			if mo != nil {
				tokens := ""
				if mo.TokenUsage != nil {
					tokens = fmt.Sprintf(", tokens: %+v", mo.TokenUsage)
				}
				if mo.Message != nil {
					toolCalls := len(mo.Message.ToolCalls)
					log.Printf("[END] %s — content_len=%d, tool_calls=%d%s", info.Name, len(mo.Message.Content), toolCalls, tokens)
				} else {
					log.Printf("[END] %s%s", info.Name, tokens)
				}
			} else {
				log.Printf("[END] %s", info.Name)
			}
			return ctx
		}).
		OnErrorFn(func(ctx context.Context, info *callbacks.RunInfo, err error) context.Context {
			log.Printf("[ERROR] %s — %v", info.Name, err)
			return ctx
		}).
		Build()
}
