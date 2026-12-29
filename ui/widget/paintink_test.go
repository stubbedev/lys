package widget

import (
	"bytes"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/anim"
)

type countLeaf struct {
	node
	paints *int
}

func (c *countLeaf) ownInk() (Widget, render.Insets, bool) { return c, render.Insets{}, true }
func (c *countLeaf) Measure(Axis, int) Sizes               { return FixedSizes(20) }
func (c *countLeaf) Paint(*render.Canvas)                  { *c.paints++ }
func (c *countLeaf) HitTest(Point) Widget                  { return nil }

type wildLeaf struct {
	Base
	paints *int
}

func (w *wildLeaf) Measure(Axis, int) Sizes { return FixedSizes(20) }
func (w *wildLeaf) Paint(*render.Canvas)    { *w.paints++ }
func (w *wildLeaf) HitTest(Point) Widget    { return nil }

func paintWithin(root Widget, w, h int, clip render.Rect) []byte {
	buf := make([]byte, render.Stride(w)*h)
	cv := render.New(buf, render.Stride(w), w, h)
	prev := cv.PushClipDevice(clip)
	cv.BeginOverlays()
	root.Paint(cv)
	cv.FlushOverlays()
	cv.FinishFocus()
	cv.PopClip(prev)
	return buf
}

func TestPaintVisitsOnlyWhatTheClipTouches(t *testing.T) {
	col := NewBox(Column, 0, 0)
	paints := 0
	for range 1000 {
		col.Append(&countLeaf{paints: &paints}, false)
	}
	SizeWithin(col, Size{W: 200, H: 20000})
	col.Arrange(render.Rect{W: 200, H: 20000})
	CollectDamage(col)
	paintWithin(col, 200, 20000, render.Rect{W: 200, H: 20})
	if paints > 2 {
		t.Errorf("a clip over one of 1000 leaves made %d Paint calls, want the leaf and its neighbour within the focus ring's reach", paints)
	}
	paints = 0
	paintUnculled(col, func() []byte { return paintWithin(col, 200, 20000, render.Rect{W: 200, H: 20}) })
	if paints != 1000 {
		t.Errorf("an unculled paint made %d Paint calls, want every one of the 1000 leaves", paints)
	}
}

func TestPaintWalksIntoANestedBoxOnlyWhenItsInkTouches(t *testing.T) {
	root := NewBox(Column, 0, 0)
	paints := 0
	for range 10 {
		row := NewBox(Row, 0, 0)
		for range 10 {
			row.Append(&countLeaf{paints: &paints}, false)
		}
		root.Append(row, false)
	}
	SizeWithin(root, Size{W: 200, H: 200})
	root.Arrange(render.Rect{W: 200, H: 200})
	paintWithin(root, 200, 200, render.Rect{X: 90, Y: 90, W: 10, H: 10})
	if paints > 4 {
		t.Errorf("a clip inside one cell made %d Paint calls, want its neighbours at most", paints)
	}
}

func TestAWidgetOutsideTheKitAlwaysPaints(t *testing.T) {
	col := NewBox(Column, 0, 0)
	paints := 0
	far := NewBox(Column, 0, 0).Append(&wildLeaf{paints: &paints}, false)
	near := &countLeaf{paints: new(int)}
	col.Append(near, false)
	col.Append(NewSpacer(10, 500), false)
	col.Append(far, false)
	SizeWithin(col, Size{W: 200, H: 600})
	col.Arrange(render.Rect{W: 200, H: 600})
	paintWithin(col, 200, 600, render.Rect{W: 10, H: 10})
	if paints != 1 {
		t.Errorf("a Base widget far from the clip painted %d times, want 1: it may paint anywhere", paints)
	}
}

type shadowingBox struct {
	*Box
	paints *int
}

func (s *shadowingBox) Paint(*render.Canvas) { *s.paints++ }

func TestAnEmbeddingTypeIsNotTrustedWithItsFieldsInk(t *testing.T) {
	col := NewBox(Column, 0, 0)
	paints := 0
	col.Append(NewSpacer(10, 500), false)
	col.Append(&shadowingBox{Box: NewBox(Column, 0, 0), paints: &paints}, false)
	SizeWithin(col, Size{W: 200, H: 600})
	col.Arrange(render.Rect{W: 200, H: 600})
	paintWithin(col, 200, 600, render.Rect{W: 10, H: 10})
	if paints != 1 {
		t.Errorf("a type shadowing Box.Paint was skipped: %d paints", paints)
	}
}

func TestAShadowAddedByAStyleExtendsTheInk(t *testing.T) {
	loadCSS(t, `.lifted { box-shadow: 0 0 0 30px #ff0000; }`)
	paints := 0
	inner := NewBox(Column, 0, 0).Append(&countLeaf{paints: &paints}, false)
	col := NewBox(Column, 0, 0).Append(NewSpacer(10, 100), false).Append(inner, false)
	SizeWithin(col, Size{W: 200, H: 200})
	col.Arrange(render.Rect{W: 200, H: 200})
	col.Paint(render.New(make([]byte, render.Stride(200)*200), render.Stride(200), 200, 200))
	clip := render.Rect{W: 200, H: 90}
	inner.AddClass("lifted")
	col.Arrange(render.Rect{W: 200, H: 200})
	CollectDamage(col)
	got := paintWithin(col, 200, 200, clip)
	if got[80*render.Stride(200)+2] != 0xff {
		t.Errorf("pixel in the shadow is %d, want the shadow's red: the box was skipped", got[80*render.Stride(200)+2])
	}
}

func cullingTree(t *testing.T) (Widget, int, int) {
	t.Helper()
	loadCSS(t, `
		.shadow { box-shadow: 4px 6px 12px #80ff0000; }
		.outline { outline: 3px solid #00ff00; outline-offset: 2px; }
		.moved { transform: translate(30px, 40px) rotate(12deg); background-color: #4040ff; }
		.blurred { filter: blur(6px); background-color: #ff00ff; }
		.faded { opacity: 0.5; background-color: #00ffff; }
		.glass { backdrop-filter: blur(4px); background-color: #20ffffff; }
		.clipped { overflow: hidden; }
		.away { position: relative; left: 60px; top: 24px; background-color: #ffff00; }
		.loud { text-shadow: 3px 3px 2px #ff0000; }
		.before::before { content: "<>"; }
	`)
	face := entryFace(t)
	mk := func(class, text string) *Box {
		b := NewBox(Column, 2, 2)
		b.AddClass(class)
		b.Append(NewLabel(TextFace{Font: face, Px: 14}, text, 0), false)
		return b
	}
	root := NewBox(Column, 6, 6)
	for _, c := range []string{"shadow", "outline", "moved", "blurred", "faded", "glass", "clipped", "away"} {
		root.Append(mk(c, c+" box with text"), false)
	}
	squeezed := NewBox(Row, 0, 0)
	squeezed.SetSizeRequest(30, 20)
	long := NewLabel(TextFace{Font: face, Px: 14}, "a label much wider than the room it was given", 0)
	squeezed.Append(long, false)
	root.Append(squeezed, false)
	shadowed := NewLabel(TextFace{Font: face, Px: 14}, "shadowed", 0)
	shadowed.AddClass("loud")
	root.Append(shadowed, false)
	pseudo := NewLabel(TextFace{Font: face, Px: 14}, "pseudo", 0)
	pseudo.AddClass("before")
	root.Append(pseudo, false)
	root.Append(NewSpinner(24), false)
	root.Append(NewButton(NewLabel(TextFace{Font: face, Px: 14}, "button", 0), 4, 4), false)
	root.Append(NewSeparator(Horizontal), false)
	controls := NewBox(Row, 4, 0)
	controls.Append(NewSwitch(true), false)
	controls.Append(NewSymbol(SymbolChevronDown, 16), false)
	controls.Append(NewColorSwatch(render.RGBA(200, 30, 30, 160)), false)
	controls.Append(NewKbdGroup(face, "Ctrl", "Q"), false)
	root.Append(controls, false)
	root.Append(NewEntry(TextFace{Font: face, Px: 14}, 0), false)
	root.Append(NewDropdown(TextFace{Font: face, Px: 14}, []string{"first choice", "second"}, 0), false)
	root.Append(NewToggleButton(NewButtonContent(TextFace{Font: face, Px: 14}, "", "Toggle"), 4, 4), false)
	root.Append(NewShortcutRecorder(TextFace{Font: face, Px: 14}, "<Super>q"), false)
	root.Append(NewItem(face, "Item title", "An item's description"), false)
	root.Append(NewOverlay().Append(NewLabel(TextFace{Font: face, Px: 14}, "overlaid", 0)), false)
	area := NewDrawingArea(60, 20)
	area.OnDraw = func(cv *render.Canvas, r render.Rect) {
		cv.FillRect(render.Rect{X: r.X - 20, Y: r.Y - 20, W: 100, H: 60}, render.RGB(0, 90, 200))
	}
	root.Append(area, false)
	root.Append(NewCenterBox(NewLabel(TextFace{Font: face, Px: 14}, "start", 0), NewLabel(TextFace{Font: face, Px: 14}, "center", 0), NewLabel(TextFace{Font: face, Px: 14}, "end", 0)), false)
	chips := NewChipBox()
	chips.Append(NewChip(face, "first"))
	chips.Append(NewChip(face, "second"))
	root.Append(chips, false)
	root.Append(NewSegmentIndicator(3), false)
	shown := NewRevealer(NewLabel(TextFace{Font: face, Px: 14}, "revealed", 0))
	shown.SetRevealed(true)
	root.Append(shown, false)
	root.Append(NewSheet(NewLabel(TextFace{Font: face, Px: 14}, "panel", 0), NewLabel(TextFace{Font: face, Px: 14}, "under a closed sheet", 0), SheetBottom), false)
	root.Append(NewRichLabel(TextFace{Font: face, Px: 14}, "rich <b>bold</b> <i>slanted</i> <span background='#ff0'>marked</span> <u>under</u> x<sup>2</sup>", 0), false)
	tight := NewRichLabel(TextFace{Font: face, Px: 14}, "a rich label far wider than its slot <big>BIG</big>", 0)
	tight.SetSizeRequest(40, 8)
	squeezedRich := NewBox(Row, 0, 0)
	squeezedRich.SetSizeRequest(40, 8)
	squeezedRich.Append(tight, false)
	root.Append(squeezedRich, false)
	const w, h = 320, 1200
	t.Cleanup(Host(root, anim.NewClock(time.Now)))
	SizeWithin(root, Size{W: w, H: h})
	root.Arrange(render.Rect{W: w, H: h})
	CollectDamage(root)
	return root, w, h
}

func assertCullMatchesFullPaint(t *testing.T, root Widget, w, h int) {
	t.Helper()
	paintWithin(root, w, h, render.Rect{W: w, H: h})
	root.Arrange(render.Rect{W: w, H: h})
	CollectDamage(root)
	regions := []render.Rect{{W: w, H: h}}
	for _, side := range []int{7, 23, 61} {
		for y := 0; y < h; y += side + side/2 {
			for x := 0; x < w; x += side + side/2 {
				regions = append(regions, render.Rect{X: x, Y: y, W: side, H: side})
			}
		}
	}
	for i := 0; i < len(regions); i += testbuild.Sample {
		r := regions[i]
		full := paintUnculled(root, func() []byte { return paintWithin(root, w, h, r) })
		culled := paintWithin(root, w, h, r)
		if !bytes.Equal(full, culled) {
			t.Fatalf("%s", cullDiff(full, culled, w, h, r))
		}
	}
}

func paintUnculled(root Widget, paint func() []byte) []byte {
	var trees []*treeState
	walkWidgets(root, func(w Widget) bool {
		if n := nodeOf(w); n != nil {
			if t := n.scratch(); !slices.Contains(trees, t) {
				trees = append(trees, t)
			}
		}
		return true
	})
	for _, t := range trees {
		t.unculled = true
	}
	defer func() {
		for _, t := range trees {
			t.unculled = false
		}
	}()
	return paint()
}

func cullDiff(full, culled []byte, w, h int, r render.Rect) string {
	stride := render.Stride(w)
	for y := range h {
		for x := range w {
			at := y*stride + x*4
			if !bytes.Equal(full[at:at+4], culled[at:at+4]) {
				return fmt.Sprintf("clip %+v: (%d,%d) is %v culled, %v in full", r, x, y, culled[at:at+4], full[at:at+4])
			}
		}
	}
	return "lengths differ"
}

func TestCulledPaintMatchesFullPaintOverEffects(t *testing.T) {
	root, w, h := cullingTree(t)
	assertCullMatchesFullPaint(t, root, w, h)
}

func TestCulledPaintMatchesFullPaintOverTheShowcase(t *testing.T) {
	show := buildShowcase(t)
	SizeWithin(show.root, Size{W: showW, H: showH})
	show.root.Arrange(render.Rect{W: showW, H: showH})
	CollectDamage(show.root)
	assertCullMatchesFullPaint(t, show.root, showW, showH)
}

func TestPlainLabelsLeaveTheirBoxBounded(t *testing.T) {
	face := entryFace(t)
	col := NewBox(Column, 4, 4)
	var labels []*Label
	for i := range 200 {
		l := NewLabel(TextFace{Font: face, Px: 14}, fmt.Sprintf("row %d", i), 0)
		labels = append(labels, l)
		col.Append(l, false)
	}
	SizeWithin(col, Size{W: 300, H: 5000})
	col.Arrange(render.Rect{W: 300, H: 5000})
	CollectDamage(col)
	for _, l := range labels {
		if !l.inkClosed {
			t.Fatalf("label %q is left unbounded with a plain single line", l.Text())
		}
	}
	if !col.inkClosed {
		t.Error("a box of plain labels is left unbounded")
	}
}

// plainRow builds on a Box and paints as the Box does, as an app's row
// type does.
type plainRow struct{ *Box }

// wrappedRow builds on a type that paints on its own.
type wrappedRow struct{ *shadowingBox }

func TestAnEmbeddingTypeThatPaintsAsItsFieldKeepsItsInk(t *testing.T) {
	paints := 0
	row := &plainRow{Box: NewBox(Column, 0, 0).Append(&countLeaf{paints: &paints}, false)}
	col := NewBox(Column, 0, 0).Append(row, false)
	SizeWithin(col, Size{W: 200, H: 600})
	col.Arrange(render.Rect{W: 200, H: 600})
	if !row.inkClosed {
		t.Error("a row type that paints as its Box is left unbounded, so it is never culled")
	}
}

func TestATypeOnTopOfOneThatPaintsItselfIsNotTrusted(t *testing.T) {
	col := NewBox(Column, 0, 0)
	paints := 0
	col.Append(NewSpacer(10, 500), false)
	col.Append(&wrappedRow{&shadowingBox{Box: NewBox(Column, 0, 0), paints: &paints}}, false)
	SizeWithin(col, Size{W: 200, H: 600})
	col.Arrange(render.Rect{W: 200, H: 600})
	paintWithin(col, 200, 600, render.Rect{W: 10, H: 10})
	if paints != 1 {
		t.Errorf("a type promoting a shadowing Paint was skipped: %d paints", paints)
	}
}

func TestAWrappedLabelIsBoundedWhileItsRowsFit(t *testing.T) {
	face := entryFace(t)
	fits := NewLabel(TextFace{Font: face, Px: 14}, "A description that wraps over a few rows of this narrow label.", 0)
	fits.SetWrap(true)
	long := NewLabel(TextFace{Font: face, Px: 14}, "Unbreakable_words_like_this_one_are_wider_than_the_label_itself.", 0)
	long.SetWrap(true)
	col := NewBox(Column, 4, 4).Append(fits, false).Append(long, false)
	SizeWithin(col, Size{W: 160, H: 400})
	col.Arrange(render.Rect{W: 160, H: 400})
	if !fits.inkClosed {
		t.Error("a wrapped label whose rows fit its box is left unbounded")
	}
	if long.inkClosed {
		t.Error("a wrapped label with a row wider than its box is bounded by it")
	}
}

// farColumn places w below a tall spacer, so a clip over the column's
// top misses it, and settles the column.
func farColumn(t *testing.T, w Widget) *Box {
	t.Helper()
	col := NewBox(Column, 0, 0).Append(NewSpacer(10, 500), false).Append(w, false)
	t.Cleanup(Host(col, anim.NewClock(time.Now)))
	SizeWithin(col, Size{W: 300, H: 600})
	col.Arrange(render.Rect{W: 300, H: 600})
	CollectDamage(col)
	return col
}

func TestTheAuditedKitWidgetsAreBounded(t *testing.T) {
	face := entryFace(t)
	stack := NewStack().Add("a", NewLabel(TextFace{Font: face, Px: 14}, "page a", 0)).Add("b", NewLabel(TextFace{Font: face, Px: 14}, "page b", 0))
	for name, mk := range map[string]func() Widget{
		"switch":            func() Widget { return NewSwitch(true) },
		"entry":             func() Widget { return NewEntry(TextFace{Font: face, Px: 14}, 0) },
		"search entry":      func() Widget { return NewSearchEntry(TextFace{Font: face, Px: 14}, "find") },
		"spin button":       func() Widget { return NewSpinButton(TextFace{Font: face, Px: 14}, 0, 0, 10, 1, 0) },
		"closed dropdown":   func() Widget { return NewDropdown(TextFace{Font: face, Px: 14}, []string{"one", "two"}, 0) },
		"symbol":            func() Widget { return NewSymbol(SymbolChevronDown, 16) },
		"button content":    func() Widget { return NewButtonContent(TextFace{Font: face, Px: 14}, "", "Apply") },
		"toggle button":     func() Widget { return NewToggleButton(NewLabel(TextFace{Font: face, Px: 14}, "on", 0), 4, 4) },
		"shortcut recorder": func() Widget { return NewShortcutRecorder(TextFace{Font: face, Px: 14}, "<Super>q") },
		"keycaps":           func() Widget { return NewKbdGroup(face, "Ctrl", "Q") },
		"item":              func() Widget { return NewItem(face, "Title", "A description") },
		"item group":        func() Widget { return NewItemGroup(NewItem(face, "Title", "")) },
		"overlay":           func() Widget { return NewOverlay().Append(NewLabel(TextFace{Font: face, Px: 14}, "over", 0)) },
		"stack":             func() Widget { return stack },
		"drawing area":      func() Widget { return NewDrawingArea(40, 40) },
		"color swatch":      func() Widget { return NewColorSwatch(render.RGB(10, 200, 30)) },
		"center box": func() Widget {
			return NewCenterBox(NewLabel(TextFace{Font: face, Px: 14}, "a", 0), NewLabel(TextFace{Font: face, Px: 14}, "b", 0), nil)
		},
		"closed sheet": func() Widget {
			return NewSheet(NewLabel(TextFace{Font: face, Px: 14}, "panel", 0), NewLabel(TextFace{Font: face, Px: 14}, "body", 0), SheetBottom)
		},
		"segment indicator": func() Widget { return NewSegmentIndicator(4) },
		"chip box":          func() Widget { return NewChipBox() },
		"rich label": func() Widget {
			return NewRichLabel(TextFace{Font: face, Px: 14}, "plain <b>bold</b> <span background='#ff0'>marked</span>", 0)
		},
		"revealer at rest": func() Widget {
			r := NewRevealer(NewLabel(TextFace{Font: face, Px: 14}, "shown", 0))
			r.SetRevealed(true)
			return r
		},
	} {
		w := mk()
		col := farColumn(t, w)
		if !nodeOf(w).inkClosed {
			t.Errorf("a %s is left unbounded", name)
		}
		if !col.inkClosed || !inkOutsideClip(clippedCanvas(render.Rect{W: 300, H: 20}), nodeOf(w)) {
			t.Errorf("a %s far below a clip is not culled", name)
		}
	}
}

// clippedCanvas is a 300x600 canvas clipped to clip.
func clippedCanvas(clip render.Rect) *render.Canvas {
	cv := render.New(make([]byte, render.Stride(300)*600), render.Stride(300), 300, 600)
	cv.PushClipDevice(clip)
	return cv
}

func TestAKitWidgetPaintingBeyondItsFaceStaysUnbounded(t *testing.T) {
	face := entryFace(t)
	drop := NewDropdown(TextFace{Font: face, Px: 14}, []string{"one", "two"}, 0)
	farColumn(t, drop)
	drop.popover.list = NewCommand(TextFace{Font: face, Px: 14}, "")
	drop.resettleInk()
	if nodeOf(drop).inkClosed {
		t.Error("a dropdown whose list is open is bounded by its face")
	}
	entry := NewEntry(TextFace{Font: face, Px: 14}, 0)
	entry.Completion = func(string) []string { return []string{"alpha", "alphabet"} }
	farColumn(t, entry)
	entry.SetText("al")
	entry.recomputeCompletion()
	if !entry.completionOpen() {
		t.Fatal("the completion list did not open")
	}
	if entry.inkClosed {
		t.Error("an entry with its completion list hanging below is bounded by its field")
	}
	c := pinAnimClock(t)
	sheet := NewSheet(NewLabel(TextFace{Font: face, Px: 14}, "panel", 0), NewLabel(TextFace{Font: face, Px: 14}, "body", 0), SheetBottom)
	sheetCol := farColumn(t, sheet)
	c.hostTree(t, sheetCol)
	sheet.SetOpen(true)
	c.step()
	sheetCol.Arrange(render.Rect{W: 300, H: 600})
	if !sheet.showing() || sheet.inkClosed {
		t.Error("a sheet whose panel slides in over its edge is bounded")
	}
	rev := NewRevealer(NewLabel(TextFace{Font: face, Px: 14}, "lifted", 0))
	rev.SetTransition(RevealLift)
	revCol := farColumn(t, rev)
	c.hostTree(t, revCol)
	rev.SetRevealed(true)
	c.step()
	if rev.progress <= 0 || rev.progress >= 1 || rev.inkClosed {
		t.Errorf("a revealer scaling its child up (progress %v) is bounded", rev.progress)
	}
	c.drive()
	if !rev.inkClosed {
		t.Error("a revealer at rest after its lift is left unbounded")
	}
	chips := NewChipBox()
	farColumn(t, chips)
	chips.dropAt = 0
	chips.resettleInk()
	if chips.inkClosed {
		t.Error("a chip box showing its drop indicator is bounded")
	}
}

func TestARestyledBoxKeepsAnUnboundedChildOpen(t *testing.T) {
	loadCSS(t, `.tinted { background-color: #102030; }`)
	paints := 0
	far := NewBox(Column, 0, 0).Append(&wildLeaf{paints: &paints}, false)
	col := farColumn(t, far)
	far.AddClass("tinted")
	CollectDamage(col)
	paintWithin(col, 300, 600, render.Rect{W: 10, H: 10})
	if paints != 1 {
		t.Errorf("a Base widget in a restyled box painted %d times, want 1: the restyle forgot it may paint anywhere", paints)
	}
}

func TestAHiddenWidgetLeavesItsAncestorsBounded(t *testing.T) {
	paints := 0
	hidden := NewBox(Column, 0, 0).Append(&wildLeaf{paints: &paints}, false)
	hidden.SetVisible(false)
	row := NewBox(Row, 0, 0).Append(NewSpacer(20, 20), false).Append(hidden, false)
	col := farColumn(t, row)
	if !row.inkClosed || !col.inkClosed {
		t.Error("a hidden unbounded widget leaves its ancestors unbounded")
	}
	hidden.SetVisible(true)
	if row.inkClosed {
		t.Error("an unbounded widget shown again leaves its ancestors bounded")
	}
}

func TestAStylePartLeavesItsOwnerBounded(t *testing.T) {
	sw := NewSwitch(false)
	farColumn(t, sw)
	if !sw.inkClosed {
		t.Error("a switch is left unbounded by its knob")
	}
	if sw.inkBox.Intersect(render.Rect{W: 300, H: 400}) != (render.Rect{}) {
		t.Errorf("a switch's ink %+v reaches the top of the column", sw.inkBox)
	}
}

func TestAValueTypeOnAKitWidgetKeepsItsInk(t *testing.T) {
	row := valueRow{NewBox(Row, 0, 0).Append(NewSpacer(10, 10), false)}
	farColumn(t, row)
	if !row.inkClosed {
		t.Error("a value type embedding a *Box is left unbounded")
	}
}

// valueRow builds on a *Box by value, as an app's keycaps type does.
type valueRow struct{ *Box }

func TestAPartStyledFirstInPaintLeavesTheLayoutSettled(t *testing.T) {
	face := entryFace(t)
	drop := NewDropdown(TextFace{Font: face, Px: 14}, []string{"one", "two"}, 0)
	col := farColumn(t, drop)
	if col.relayout {
		t.Fatal("the column owes a layout before the paint")
	}
	paintWithin(col, 300, 600, render.Rect{W: 300, H: 600})
	if col.relayout {
		t.Error("the dropdown's face part, styled first by its paint, sent the column back to layout")
	}
}

func TestAPartsShadowReachesItsOwnersInk(t *testing.T) {
	loadCSS(t, `switch slider { box-shadow: 0 0 0 9px #ff0000; }`)
	sw := NewSwitch(true)
	col := farColumn(t, sw)
	paintWithin(col, 300, 600, render.Rect{W: 300, H: 600})
	if want := render.UniformInsets(9).Grow(sw.bounds); sw.inkBox.Intersect(want) != want {
		t.Errorf("a switch's ink %+v does not hold its knob's 9 px shadow past its bounds %+v", sw.inkBox, sw.bounds)
	}
}
