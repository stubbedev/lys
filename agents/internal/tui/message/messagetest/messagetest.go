// Package messagetest changes messages the way a streaming turn does.
package messagetest

import (
	"slices"
	"time"

	"github.com/stubbedev/lys/agents/internal/tui/message"
)

func AppendContent(m *message.Message, delta string) {
	appendPart(m, &message.TextContent{Text: delta}, func(c *message.TextContent) { c.Text += delta })
}

func AppendReasoningContent(m *message.Message, delta string) {
	started := &message.ReasoningContent{Thinking: delta, StartedAt: time.Now().Unix()}
	appendPart(m, started, func(c *message.ReasoningContent) { c.Thinking += delta })
}

func FinishThinking(m *message.Message) {
	if c := streamedPart[message.ReasoningContent](m); c != nil && c.FinishedAt == 0 {
		c.FinishedAt = time.Now().Unix()
	}
}

func AddFinish(m *message.Message, reason message.FinishReason) {
	m.Parts = slices.DeleteFunc(m.Parts, func(part message.ContentPart) bool {
		_, ok := part.(message.Finish)
		return ok
	})
	m.Parts = append(m.Parts, message.Finish{Reason: reason, Time: time.Now().Unix()})
}

// Clone copies the message so that a later delta to either leaves the other
// alone.
func Clone(m *message.Message) message.Message {
	clone := *m
	clone.Parts = slices.Clone(m.Parts)
	for i, part := range clone.Parts {
		switch c := part.(type) {
		case *message.TextContent:
			clone.Parts[i] = copyOf(c)
		case *message.ReasoningContent:
			clone.Parts[i] = copyOf(c)
		}
	}
	return clone
}

func copyOf[T any](v *T) *T {
	c := *v
	return &c
}

type streamed[T any] interface {
	*T
	message.ContentPart
}

func appendPart[T any, P streamed[T]](m *message.Message, first P, grow func(P)) {
	if part := streamedPart[T, P](m); part != nil {
		grow(part)
		return
	}
	m.Parts = append(m.Parts, first)
}

// streamedPart is the first T of the message, held by pointer from then on so
// that it grows in place.
func streamedPart[T any, P streamed[T]](m *message.Message) P {
	for i, part := range m.Parts {
		if p, ok := part.(P); ok {
			return p
		}
		if v, ok := any(part).(T); ok {
			p := P(&v)
			m.Parts[i] = p
			return p
		}
	}
	return nil
}
