package modeltest

import (
	"strings"

	"github.com/stubbedev/lys/agents/model/internal/eventstream/eventstreamtest"
)

// Events is a stream of server-sent events with data.
func Events(data ...string) string {
	var b strings.Builder
	for _, d := range data {
		b.WriteString("data: " + d + "\n\n")
	}
	return b.String()
}

// AnthropicEnd is the end of an answer of Anthropic that stopped for
// reason.
func AnthropicEnd(reason string) string {
	return Events(`{"type":"message_delta","delta":{"stop_reason":"`+reason+`"}}`, `{"type":"message_stop"}`)
}

// AnthropicText is a block of text in an answer of Anthropic, and leaves
// the answer open.
func AnthropicText(pieces ...string) string {
	data := []string{`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`}
	for _, piece := range pieces {
		data = append(data, `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"`+piece+`"}}`)
	}
	return Events(append(data, `{"type":"content_block_stop","index":0}`)...)
}

// ConverseEvent is an event in an answer of Amazon Bedrock.
func ConverseEvent(kind, payload string) string { return string(eventstreamtest.Event(kind, payload)) }
