package widget

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/anim"
)

func TestASettledTreeOfFieldsPaintsNothingMore(t *testing.T) {
	face := entryFace(t)
	root := NewBox(Column, 6, 6)
	root.Append(NewDropdown(TextFace{Font: face, Px: 14}, []string{"one", "two"}, 1), false)
	root.Append(NewEntry(TextFace{Font: face, Px: 14}, 0), false)
	root.Append(NewSearchEntry(TextFace{Font: face, Px: 14}, "find"), false)
	root.Append(NewComboboxEntry(TextFace{Font: face, Px: 14}, ComboboxOption[string]{Value: "a", Label: "Alpha"}), false)
	t.Cleanup(Host(root, anim.NewClock(time.Now)))
	SizeWithin(root, Size{W: 300, H: 300})
	root.Arrange(render.Rect{W: 300, H: 300})
	CollectDamage(root)
	paintWithin(root, 300, 300, render.Rect{W: 300, H: 300})
	root.Arrange(render.Rect{W: 300, H: 300})
	if rects, any := CollectDamage(root); any || len(rects) > 0 {
		t.Errorf("a still dropdown and entries damage %v after their first paint, want nothing", rects)
	}
}
