package search

import (
	"context"
	"fmt"
)

type aiChatIDKey struct{}

// WithAIChatID tags ctx with the chat that a request or a tool call is of.
func WithAIChatID(ctx context.Context, chatID string) context.Context {
	if chatID == "" {
		return ctx
	}
	return context.WithValue(ctx, aiChatIDKey{}, chatID)
}

// AIChatIDFromContext returns the chat id WithAIChatID tagged ctx with.
func AIChatIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(aiChatIDKey{}).(string)
	return id
}

func backendFailure(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errAIBackendFailed, fmt.Sprintf(format, args...))
}
