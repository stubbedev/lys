package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

type labelledButton struct {
	*Button
	label string
}

func TestAWidgetBuiltOnAButtonHoversAsTheButtonDoes(t *testing.T) {
	defer SetAnimationsInstant(true)()
	sheet := NewStylesheet(`
		:root { --tint: #3366cc80; }
		.entry:hover { background-color: var(--tint); }
		.entry:active { background-color: #993366cc; }
	`, StylePriorityApplication)
	root := NewBox(Row, 0, 0)
	SetStyleRoot(root)
	root.AttachStylesheet(sheet)
	t.Cleanup(func() { root.DetachStylesheet(sheet) })
	plain := NewButton(NewBox(Row, 0, 0), 0, 0)
	plain.AddClass("entry")
	wrapped := &labelledButton{Button: NewButton(NewBox(Row, 0, 0), 0, 0), label: "x"}
	wrapped.AddClass("entry")
	root.Append(plain, false)
	root.Append(wrapped, false)
	root.Arrange(render.Rect{W: 200, H: 40})

	if got := StyleBackground(plain); got.A() != 0 {
		t.Fatalf("the resting plain button fills %#08x, want none", uint32(got))
	}
	plain.SetHovered(true)
	hovered := StyleBackground(plain)
	plain.SetHovered(false)
	if got := StyleBackground(wrapped); got.A() != 0 {
		t.Fatalf("the resting widget on a button fills %#08x, want none", uint32(got))
	}
	wrapped.SetHovered(true)
	if got := StyleBackground(wrapped); got != hovered || got.A() == 0 {
		t.Fatalf("the hovered widget on a button fills %#08x, want the button's %#08x", uint32(got), uint32(hovered))
	}
	wrapped.SetPressed(true)
	if got := StyleBackground(wrapped); got == hovered || got.A() <= hovered.A() {
		t.Fatalf("the pressed widget on a button fills %#08x, want a pressed tint deeper than the hover's %#08x", uint32(got), uint32(hovered))
	}
}
