package widget

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// atEachScale runs f under the dark theme at scale 1 and at scale 2.
func atEachScale(t *testing.T, f func(t *testing.T, scale int)) {
	t.Helper()
	for _, scale := range []int{1, 2} {
		t.Run(fmt.Sprintf("%dx", scale), func(t *testing.T) {
			SetTheme(DarkTheme().WithScale(float64(scale)))
			defer SetTheme(nil)
			f(t, scale)
		})
	}
}

// A notebook's overflow arrows, a closable tab's close box and a
// painted tab name follow the theme scale.
func TestANotebookTabStripFollowsTheThemeScale(t *testing.T) {
	atEachScale(t, func(t *testing.T, scale int) {
		face := goldenFace(t)
		n := NewNotebook(face)
		n.Closable = true
		for i := range 12 {
			n.AppendTab(fmt.Sprintf("Document %d", i), NewSpacer(0, 0))
		}
		arrangeTree(t, n, 200*scale, 100*scale)
		arrows := n.arrowRects()
		if arrows[0].Empty() {
			t.Fatal("twelve tabs in a narrow notebook show no overflow arrows")
		}
		if got, want := arrows[0].W, tabArrowW*scale; got != want || arrows[1].W != want {
			t.Errorf("the overflow arrows are %d and %d wide, want %d", got, arrows[1].W, want)
		}
		tab := n.tabs[0]
		closable := n.tabContent(tab, Row, Unknown).Nat
		n.Closable = false
		plain := n.tabContent(tab, Row, Unknown).Nat
		if got, want := closable-plain, tabCloseW*scale; got != want {
			t.Errorf("the close box adds %d to a tab, want %d", got, want)
		}
		if got, want := n.tabContent(tab, Column, Unknown).Nat, face.Shape(tab.name, float64(tabTextPx*scale)).LineHeight(); got != want {
			t.Errorf("a painted tab name is %d tall, want the %dpx line of text %d", got, tabTextPx*scale, want)
		}
	})
}

// A paned's handle and the slop around it that still grabs follow the
// theme scale; a press one pixel past the slop misses.
func TestAPanedHandleFollowsTheThemeScale(t *testing.T) {
	atEachScale(t, func(t *testing.T, scale int) {
		p := NewPaned(Row, NewSpacer(0, 0), NewSpacer(0, 0))
		arrangeTree(t, p, 400*scale, 100*scale)
		h := p.handleRect()
		if got, want := h.W, panedHandleW*scale; got != want {
			t.Errorf("the handle is %d wide, want %d", got, want)
		}
		slop := panedHandleSlop * scale
		y := h.Y + h.H/2
		if !p.inHandle(Point{X: h.X - slop, Y: y}) {
			t.Errorf("a press %d before the handle misses it", slop)
		}
		if p.inHandle(Point{X: h.X - slop - 1, Y: y}) {
			t.Errorf("a press %d before the handle grabs it", slop+1)
		}
	})
}

// An unstyled progress ring, separator and switch, and a slider's
// trough, take their sizes at the theme scale.
func TestUnstyledControlsTakeTheirSizesAtTheThemeScale(t *testing.T) {
	atEachScale(t, func(t *testing.T, scale int) {
		ring := NewProgressRing(0.5)
		if got, want := ring.diameter(), progressRingSize*scale; got != want {
			t.Errorf("the progress ring is %d across, want %d", got, want)
		}
		sep := NewSeparator(Horizontal)
		if got, want := sep.Measure(Column, Unknown).Nat, sepThickness*scale; got != want {
			t.Errorf("the separator is %d thick, want %d", got, want)
		}
		sw := NewSwitch(false)
		if got, want := sw.pill(sw.style(sw)), (Size{W: switchPillW * scale, H: switchPillH * scale}); got != want {
			t.Errorf("the switch's track is %v, want %v", got, want)
		}
		s := NewSlider(0, 1, 0.1, 0.5)
		if got, want := s.Measure(Row, Unknown).Nat, sliderLength*scale; got < want {
			t.Errorf("the slider is %d long, want at least its %d trough", got, want)
		}
		if sz := s.Measure(Row, Unknown); sz.Min != sz.Nat {
			t.Errorf("the slider shortens to %d of %d, asked by nobody", sz.Min, sz.Nat)
		}
		s.SetLeastLength(sliderLength / 2)
		if sz := s.Measure(Row, Unknown); sz.Nat-sz.Min != sliderLength/2*scale {
			t.Errorf("the slider shortens to %d of %d, want by %d", sz.Min, sz.Nat, sliderLength/2*scale)
		}
		if got, want := s.troughThickness(), sliderThick*scale; got != want {
			t.Errorf("the slider's trough is %d thick, want %d", got, want)
		}
	})
}

// A toast's padding, the gap before its action and the action's own
// padding, and the gap under its title, follow the theme scale.
func TestAToastFollowsTheThemeScale(t *testing.T) {
	atEachScale(t, func(t *testing.T, scale int) {
		face := goldenFace(t)
		plain := NewToast(face, "", 0)
		if got, want := plain.Measure(Row, Unknown).Min, 2*toastPadX*scale; got != want {
			t.Errorf("an empty toast is %d wide at least, want its padding %d", got, want)
		}
		acted := NewToast(face, "", 0)
		acted.SetAction("Undo", func() {})
		px := Current().TextSize
		adv := int(face.Shape("Undo", px).Advance() + 0.5)
		if got, want := acted.Measure(Row, Unknown).Min-plain.Measure(Row, Unknown).Min, (toastGap+2*toastBtnPadX)*scale+adv; got != want {
			t.Errorf("an action adds %d to a toast, want its gap and padding around its text, %d", got, want)
		}
		titled := NewToast(face, "Saved", 0)
		described := NewToast(face, "Saved", 0)
		described.SetDescription("Draft")
		gap := described.Measure(Column, Unknown).Nat - titled.Measure(Column, Unknown).Nat - face.Shape("Draft", px).LineHeight()
		if want := toastLineGap * scale; gap != want {
			t.Errorf("the description sits %d under the title, want %d", gap, want)
		}
	})
}

// A tree's indent, its leaf gap and its toggle's padding follow the
// theme scale, and so do a navigation view's back button and a sheet's
// padding.
func TestTreeNavigationAndSheetInsetsFollowTheThemeScale(t *testing.T) {
	atEachScale(t, func(t *testing.T, scale int) {
		if got, want := (&indentGuides{depth: 3}).Measure(Row, Unknown).Nat, 3*indentStep*scale; got != want {
			t.Errorf("three levels indent %d, want %d", got, want)
		}
		tree := NewFlatTree([]TreeRow[string]{{Value: "root", Children: []TreeRow[string]{{Value: "leaf"}}}})
		cell := TreeCell(tree, 14, nil)
		branch := cell(FlatRow[string]{Depth: 0, Value: "root"}).(*Box)
		toggle, ok := branch.Children()[1].(*Button)
		if !ok {
			t.Fatalf("a branch's second part is a %T, want its toggle", branch.Children()[1])
		}
		if toggle.padding != treeTogglePad*scale || toggle.radius != treeToggleRadius*scale {
			t.Errorf("the toggle pads %d and rounds %d, want %d and %d", toggle.padding, toggle.radius, treeTogglePad*scale, treeToggleRadius*scale)
		}
		leaf := cell(FlatRow[string]{Depth: 1, Value: "leaf", Leaf: true}).(*Box)
		if got, want := leaf.Children()[1].Measure(Row, Unknown).Nat, treeLeafGap*scale; got != want {
			t.Errorf("a leaf keeps %d where a toggle sits, want %d", got, want)
		}
		v := NewNavigationView(TextFace{Font: goldenFace(t), Px: 14}, &NavigationPage{Title: "Root", W: NewSpacer(0, 0)})
		if v.back.padding != 8*scale || v.back.radius != 4*scale {
			t.Errorf("the back button pads %d and rounds %d, want %d and %d", v.back.padding, v.back.radius, 8*scale, 4*scale)
		}
		sheet := NewSheet(NewSpacer(0, 0), NewSpacer(0, 0), SheetRight)
		if got, want := sheet.panel.Padding(), render.UniformInsets(sheetPad*scale); got != want {
			t.Errorf("the sheet's panel pads %v, want %v", got, want)
		}
		if got, want := sheet.width, sheetWidth*scale; got != want {
			t.Errorf("a side sheet is at most %d wide, want %d", got, want)
		}
	})
}

// A menu's indicator column, shortcut gap and separator band follow the
// theme scale: a check row is as much wider as the scaled column.
func TestAMenuFollowsTheThemeScale(t *testing.T) {
	atEachScale(t, func(t *testing.T, scale int) {
		face := goldenFace(t)
		tf := TextFace{Font: face, Px: float64(14 * scale)}
		plain := NewMenu(tf, MenuItem{Label: "Wrap"})
		checked := NewMenu(tf, MenuItem{Label: "Wrap", Kind: ItemCheck})
		arrangeTree(t, plain, 400*scale, 200*scale)
		arrangeTree(t, checked, 400*scale, 200*scale)
		if got, want := checked.Measure(Row, Unknown).Nat-plain.Measure(Row, Unknown).Nat, menuIndicatorColumn*scale; got != want {
			t.Errorf("a check row is %d wider, want the indicator column %d", got, want)
		}
		sep := NewMenu(tf, MenuItem{Label: "A"}, MenuItem{Kind: ItemSeparator}, MenuItem{Label: "B"})
		if got, want := sep.band(1, sep.bandH()), menuSeparatorBand*scale; got != want {
			t.Errorf("a separator's band is %d, want %d", got, want)
		}
	})
}

// A popover keeps its gap from the trigger at the theme scale.
func TestThePopoverGapFollowsTheThemeScale(t *testing.T) {
	atEachScale(t, func(t *testing.T, scale int) {
		if got, want := PopoverGap(), popoverGap*scale; got != want {
			t.Errorf("a popover keeps %d from its trigger, want %d", got, want)
		}
	})
}
