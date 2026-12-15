package widget

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/widget/css"
)

// atThemeScales runs f under a theme at scale 1 and at scale 2.
func atThemeScales(t *testing.T, f func(t *testing.T, scale int)) {
	t.Helper()
	for _, scale := range []int{1, 2} {
		t.Run(fmt.Sprintf("%dx", scale), func(t *testing.T) {
			SetTheme(DarkTheme().WithScale(float64(scale)))
			defer SetTheme(nil)
			f(t, scale)
		})
	}
}

// A dropdown's face starts its label where an entry's text starts,
// keeps the chevron's slot clear at its end and stands an entry's
// height, every length twice as long at scale 2.
func TestADropdownFaceFollowsTheThemeScale(t *testing.T) {
	atThemeScales(t, func(t *testing.T, scale int) {
		d := NewDropdown(TextFace{Font: entryFace(t), Px: Current().PxF(14)}, []string{"Alpha", "Beta"}, 0)
		arrangeTree(t, d, 400*scale, 100*scale)
		b := d.Bounds()
		_, lx, end, _ := d.faceLayout()
		if got, want := lx-b.X, entryPadX*scale; got != want {
			t.Errorf("the label starts %d in, want %d", got, want)
		}
		if got, want := b.X+b.W-end, dropdownChevronW*scale; got != want {
			t.Errorf("the chevron's slot is %d wide, want %d", got, want)
		}
		if got, want := d.Measure(Column, Unknown).Nat, entryMinHeight*scale; got != want {
			t.Errorf("the face is %d tall, want %d", got, want)
		}
		if got, want := d.Measure(Row, Unknown).Min, dropdownMinW*scale; got < want {
			t.Errorf("the face's least width is %d, under the %d floor", got, want)
		}
	})
}

// An unstyled field pads its text and stands as tall as scale 1 has
// it, twice that at scale 2, and its GTK text width doubles with it.
func TestAnEntryFollowsTheThemeScale(t *testing.T) {
	atThemeScales(t, func(t *testing.T, scale int) {
		e := NewEntry(TextFace{Font: entryFace(t), Px: Current().PxF(14)}, 0)
		arrangeTree(t, e, 400*scale, 100*scale)
		in := e.textInsets()
		if got, want := in.Left, entryPadX*scale; got != want {
			t.Errorf("the text starts %d in, want %d", got, want)
		}
		if got, want := e.Measure(Column, Unknown).Nat, entryMinHeight*scale; got != want {
			t.Errorf("the field is %d tall, want %d", got, want)
		}
		if got, want := GTKTextWidth(), gtkTextWidth*scale; got != want {
			t.Errorf("GTK's text width is %d, want %d", got, want)
		}
		if got, want := scrollStep(), scrollStepPx*scale; got != want {
			t.Errorf("a wheel step is %d, want %d", got, want)
		}
	})
}

// An expander's header keeps its padding, chevron and gap, each twice
// as long at scale 2; the chevron stays centred in its slot.
func TestAnExpanderHeaderFollowsTheThemeScale(t *testing.T) {
	var chevronEnd int
	atThemeScales(t, func(t *testing.T, scale int) {
		e := NewExpander(entryFace(t), "", nil)
		if got, want := e.Measure(Row, Unknown).Nat, (2*headerPadX+chevronSize+headerGap)*scale; got != want {
			t.Errorf("an empty header is %d wide, want %d", got, want)
		}
		arrangeTree(t, e, 300*scale, 100*scale)
		head := e.headerRect()
		c := e.chevron()
		end := head.X + head.W - max(c.ax, c.tx, c.bx)
		if end <= headerPadX*scale {
			t.Errorf("the chevron ends %d from the header's end, inside its %d padding", end, headerPadX*scale)
		}
		if scale == 1 {
			chevronEnd = end
		} else if want := chevronEnd * scale; end != want {
			t.Errorf("the chevron ends %d from the header's end, want %d", end, want)
		}
	})
}

// A frame pads its child and spaces its label at scale, its outline's
// corner and border too.
func TestAFrameFollowsTheThemeScale(t *testing.T) {
	atThemeScales(t, func(t *testing.T, scale int) {
		f := NewFrame(entryFace(t), "Frame", NewSpacer(10, 10))
		if got, want := f.inner.Padding(), render.UniformInsets(framePad*scale); got != want {
			t.Errorf("the frame pads its child %v, want %v", got, want)
		}
		if got, want := f.column.Spacing(), frameGap*scale; got != want {
			t.Errorf("the label is %d over the outline, want %d", got, want)
		}
		if got, want := f.border.surfaceRadius, frameRadius*scale; got != want {
			t.Errorf("the outline rounds %d, want %d", got, want)
		}
		if got, want := f.border.surfaceRing, frameRing*scale; got != want {
			t.Errorf("the outline is %d wide, want %d", got, want)
		}
	})
}

// An item spaces its line from its wide control and its texts from one
// another at scale.
func TestAnItemsGapsFollowTheThemeScale(t *testing.T) {
	atThemeScales(t, func(t *testing.T, scale int) {
		it := NewItem(entryFace(t), "Title", "Description")
		if got, want := it.stack.Spacing(), itemGap*scale; got != want {
			t.Errorf("the line is %d over the wide control, want %d", got, want)
		}
		if got, want := it.details.Spacing(), itemTextGap*scale; got != want {
			t.Errorf("the details are %d apart, want %d", got, want)
		}
		if got, want := it.actions.Spacing(), itemActionGap*scale; got != want {
			t.Errorf("the actions are %d apart, want %d", got, want)
		}
		if got, want := ItemColumnWidth(), gtkTextWidth*scale; got != want {
			t.Errorf("the control column is %d, want %d", got, want)
		}
	})
}

// A card-framed list pads its rows inside its border, and a row's text
// inset lines its text up with an entry's, at scale.
func TestACardListFollowsTheThemeScale(t *testing.T) {
	atThemeScales(t, func(t *testing.T, scale int) {
		l := NewList(&sliceModel{rows: []Widget{newStub(60, 20)}}, 20*scale)
		l.AddClass(css.Card)
		arrangeTree(t, l, 200*scale, 200*scale)
		v := l.style(l)
		if got, want := v.Padding.Left, cardListPad*scale; got != want {
			t.Errorf("the card list pads %d, want %d", got, want)
		}
		if got, want := borderOf(v).Left+v.Padding.Left+CardListRowInset(), entryPadX*scale; got != want {
			t.Errorf("a row's text starts %d in, want an entry's %d", got, want)
		}
	})
}

// The scale applies once: a theme at scale 1 keeps every length of
// these widgets at its scale-1 value, whatever scale another theme had
// before it.
func TestTheScaleOneThemeKeepsScaleOneLengths(t *testing.T) {
	SetTheme(DarkTheme().WithScale(2))
	SetTheme(DarkTheme())
	defer SetTheme(nil)
	if got := CardListRowInset(); got != entryPadX-cardListPad-1 {
		t.Errorf("the row inset is %d at scale 1", got)
	}
	if got := NewItem(entryFace(t), "Title", "").stack.Spacing(); got != itemGap {
		t.Errorf("the item gap is %d at scale 1", got)
	}
}
