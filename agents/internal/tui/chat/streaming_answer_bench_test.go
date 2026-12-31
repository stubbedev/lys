package chat

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/internal/tui/message"
	"github.com/stubbedev/lys/agents/internal/tui/styles"
	"github.com/stubbedev/lys/lib/testbuild"
)

// BenchmarkAssistantRenderStreamingAnswer measures one streaming flush of
// a long answer, and holds it to the budget the split render buys (#209):
// a flush re-renders only the unstable tail and hands back the cached
// stable side, so its cost is one copy of the answer - the string it has
// to return - and not the two full copies plus the whole-document
// re-prefix it used to pay (2.3 MB and ~1.8 ms per tick).
func BenchmarkAssistantRenderStreamingAnswer(b *testing.B) {
	sty := styles.CharmtonePantera()
	const width = 80
	var base strings.Builder
	for i := range 300 {
		fmt.Fprintf(&base, "Paragraph %d explains one more part of the answer in a sentence or two of prose.\n\n", i)
	}
	answer := &message.TextContent{Text: base.String()}
	msg := &message.Message{ID: "bench", Role: message.Assistant, Parts: []message.ContentPart{answer}}
	item := NewAssistantMessageItem(&sty, msg).(*AssistantMessageItem)
	item.SetMessage(msg)
	_ = item.Render(width)
	_ = item.Render(width)

	b.ReportAllocs()
	i := 0
	rendered := 0
	allocated := testbuild.AllocatedByAll(func() {
		for b.Loop() {
			fmt.Fprintf(&base, "tok%d ", i)
			if i%20 == 19 {
				base.WriteString("\n\n")
			}
			answer.Text = base.String()
			item.SetMessage(msg)
			rendered = len(item.Render(width))
			i++
		}
	})

	perOp := float64(allocated.Bytes) / float64(b.N)
	b.ReportMetric(perOp, "B/op-rendered")
	if budget := 1.35 * float64(rendered); perOp > budget {
		b.Fatalf("streaming flush allocates %.0f B/op, budget %.0f B/op (one copy of the %d B answer)",
			perOp, budget, rendered)
	}
}
