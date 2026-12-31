package widget

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func chipTexts(b *ChipBox) []string {
	var out []string
	for _, c := range b.Chips() {
		out = append(out, c.Text())
	}
	return out
}

func newChipBox(t *testing.T, texts ...string) *ChipBox {
	t.Helper()
	b := NewChipBox()
	for _, s := range texts {
		b.Append(NewChip(goldenFace(t), s))
	}
	return b
}

// dragChip drags c and drops it on target at p, as the router would.
func dragChip(t *testing.T, c *Chip, target *ChipBox, p Point) {
	t.Helper()
	dc := c.DragContent()
	if dc == nil {
		t.Fatal("a chip in a box offered no drag")
	}
	data, err := dc.Bytes(chipMime)
	if err != nil {
		t.Fatal(err)
	}
	if target.DragEnter(dc.Mimes, p) != chipMime {
		t.Fatal("the box refused its own kind of chip")
	}
	target.Drop(chipMime, data, p)
	dc.OnDone(0)
}

func entfernen(text string) string { return text + " entfernen" }

// The dismiss button shows while a dismiss is set and runs it; presses
// elsewhere on the chip are the chip's own, its drag handle.
func TestChipDismiss(t *testing.T) {
	c := NewChip(goldenFace(t), "clock")
	dismissed := 0
	c.SetDismiss(entfernen, func() { dismissed++ })
	arrangeTree(t, c, 200, 40)
	if !c.HasClass("dismissible") || parentOf(c.dismiss) == nil {
		t.Fatal("a dismissible chip shows no button")
	}
	db, lb := c.dismiss.Bounds(), c.label.Bounds()
	if hit := c.HitTest(Point{X: db.X + db.W/2, Y: db.Y + db.H/2}); hit != Widget(c.dismiss) {
		t.Errorf("the button's press went to %T", hit)
	}
	if hit := c.HitTest(Point{X: lb.X + 2, Y: lb.Y + lb.H/2}); hit != Widget(c) {
		t.Errorf("a press on the text went to %T, want the chip", hit)
	}
	c.dismiss.OnClick()
	if dismissed != 1 {
		t.Errorf("dismissed %d times", dismissed)
	}
	c.RemoveDismiss()
	if c.HasClass("dismissible") || len(c.row.Children()) != 1 {
		t.Error("removing the dismiss kept the button")
	}
	if NewChip(goldenFace(t), "loose").DragContent() != nil {
		t.Error("a chip in no box offered a drag")
	}
}

// A chip dropped within its box moves to the indicated place, and one
// dropped on another box moves across; OnMoved hears both.
func TestChipBoxReorders(t *testing.T) {
	a := newChipBox(t, "one", "two", "three")
	other := newChipBox(t, "four")
	col := NewBox(Column, 8, 0)
	col.Append(a, false)
	col.Append(other, false)
	arrangeTree(t, col, 400, 200)
	var moves [][3]int
	a.OnMoved = func(src *ChipBox, from, to int) {
		if src != a {
			t.Error("a reorder reported another source")
		}
		moves = append(moves, [3]int{0, from, to})
	}
	last := a.ChipAt(2).Bounds()
	dragChip(t, a.ChipAt(0), a, Point{X: last.X + last.W - 2, Y: last.Y + last.H/2})
	if got := chipTexts(a); len(got) != 3 || got[0] != "two" || got[2] != "one" {
		t.Fatalf("after the reorder %v, want one last", got)
	}
	if a.dropAt != -1 {
		t.Error("the indicator outlived the drop")
	}
	arrangeTree(t, col, 400, 200)
	var crossed []int
	other.OnMoved = func(src *ChipBox, from, to int) {
		if src != a {
			t.Error("a move across reported the wrong source")
		}
		crossed = []int{from, to}
	}
	first := other.ChipAt(0).Bounds()
	dragChip(t, a.ChipAt(0), other, Point{X: first.X + 1, Y: first.Y + first.H/2})
	if got := chipTexts(other); len(got) != 2 || got[0] != "two" || a.Len() != 2 || a.ChipAt(0).box != a || other.ChipAt(0).box != other {
		t.Errorf("across: %v in the target, %v left", got, chipTexts(a))
	}
	if len(moves) != 1 || moves[0] != [3]int{0, 0, 2} || len(crossed) != 2 || crossed[0] != 0 || crossed[1] != 0 {
		t.Errorf("moves %v, crossed %v", moves, crossed)
	}
}

// A chip inserted where it is already moves with what it hangs in; one of
// another box leaves that.
func TestAChipInsertedAgainMoves(t *testing.T) {
	b, other := newChipBox(t, "a", "b", "c"), newChipBox(t, "x")
	held := b.flow.Children()
	for _, c := range []struct {
		from, to int
		want     []string
	}{
		{2, 0, []string{"c", "a", "b"}},
		{0, 1, []string{"a", "c", "b"}},
		{0, 9, []string{"c", "b", "a"}},
		{1, 1, []string{"c", "b", "a"}},
	} {
		b.Insert(c.to, b.ChipAt(c.from))
		if got := chipTexts(b); !slices.Equal(got, c.want) {
			t.Fatalf("%d to %d leaves %q, want %q", c.from, c.to, got, c.want)
		}
		for _, w := range b.flow.Children() {
			if !slices.Contains(held, w) {
				t.Errorf("%d to %d makes a chip's place again", c.from, c.to)
			}
		}
	}
	b.Insert(1, other.ChipAt(0))
	if got := chipTexts(b); !slices.Equal(got, []string{"c", "x", "b", "a"}) || other.Len() != 0 {
		t.Errorf("a chip of another box leaves %q and %d there", got, other.Len())
	}
}

// A chip dropped back on its own place, either half of itself or the
// gap after it, reports no move.
func TestAChipDroppedWhereItWasReportsNoMove(t *testing.T) {
	b := newChipBox(t, "one", "two", "three")
	arrangeTree(t, b, 400, 100)
	moves := 0
	b.OnMoved = func(*ChipBox, int, int) { moves++ }
	two := b.ChipAt(1).Bounds()
	for _, p := range []Point{{X: two.X + 1, Y: two.Y + two.H/2}, {X: two.X + two.W - 1, Y: two.Y + two.H/2}} {
		dragChip(t, b.ChipAt(1), b, p)
	}
	if got := chipTexts(b); moves != 0 || got[1] != "two" {
		t.Errorf("%d moves reported, order %v; want none and the order kept", moves, got)
	}
}

// A drop whose payload is not the chip in flight moves nothing.
func TestChipBoxIgnoresForeignPayloads(t *testing.T) {
	b := newChipBox(t, "one", "two")
	arrangeTree(t, b, 400, 100)
	dc := b.ChipAt(0).DragContent()
	b.Drop(chipMime, []byte("not-the-token"), Point{X: 390, Y: 10})
	dc.OnDone(0)
	if got := chipTexts(b); got[0] != "one" {
		t.Errorf("a foreign payload reordered the box to %v", got)
	}
	if b.DragEnter([]string{chipMime}, Point{}) != "" {
		t.Error("the box took a chip drag with no chip in flight")
	}
}

// TestGoldenChips pins chips with a leading swatch and a dismiss
// button, and a hovering drop indicator, in both palettes.
func TestGoldenChips(t *testing.T) {
	for _, tc := range []struct {
		name string
		th   *Theme
	}{{"dark", DarkTheme()}, {"light", LightTheme()}} {
		t.Run(tc.name, func(t *testing.T) {
			SetTheme(tc.th)
			defer SetTheme(nil)
			b := newChipBox(t, "workspaces", "clock", "battery", "network")
			b.ChipAt(0).SetLeading(NewColorSwatch(render.RGB(0x3b, 0x82, 0xf6)))
			for _, c := range b.Chips()[1:] {
				c.SetDismiss(entfernen, func() {})
			}
			b.dropAt = 2
			frame := NewBox(Column, 0, 12)
			frame.Append(b, false)
			NewGolden(t, frame, "chips-"+tc.name, goldenTheme(tc.th), goldenFrame(320, 60))
		})
	}
}

// A ChipBox is a CSS box: its padding insets the chips and is part of
// the drop area; a chip nested in a chip stands out from it.
func TestChipBoxIsAStyledBox(t *testing.T) {
	loadCSS(t, `chipbox { padding: 10px; border: 1px dashed @borders; }`)
	b := newChipBox(t, "one", "two")
	group := NewChip(goldenFace(t), "group")
	inner := NewChip(goldenFace(t), "inner")
	group.SetContent(inner)
	b.Append(group)
	arrangeTree(t, b, 400, 100)
	if got := b.ChipAt(0).Bounds(); got.X != 11 || got.Y != 11 {
		t.Errorf("first chip at %v, want inset by the border and padding", got)
	}
	if b.HitTest(Point{X: 3, Y: 3}) != Widget(b) {
		t.Error("the padding is not the box's own, so no drop lands there")
	}
	if inner.style(inner).Background == group.style(group).Background {
		t.Error("a nested chip has its group's background")
	}
}

// The dismiss button reads the name the caller gives in its language,
// for the chip's text now and after it changes; lys-ui adds no words.
func TestChipDismissIsNamedInTheCallersLanguage(t *testing.T) {
	c := NewChip(goldenFace(t), "clock")
	if name := Describe(c.dismiss).Name; name != "" {
		t.Errorf("a chip without a dismiss names its button %q", name)
	}
	c.SetDismiss(entfernen, func() {})
	if name := Describe(c.dismiss).Name; name != "clock entfernen" {
		t.Errorf("dismiss button named %q, want %q", name, "clock entfernen")
	}
	c.SetText("Uhr")
	if name := Describe(c.dismiss).Name; name != "Uhr entfernen" {
		t.Errorf("after a new text the dismiss button is named %q, want %q", name, "Uhr entfernen")
	}
}

func TestChipDismissWithoutANameOrActionPanics(t *testing.T) {
	for name, set := range map[string]func(*Chip){
		"no name":   func(c *Chip) { c.SetDismiss(nil, func() {}) },
		"no action": func(c *Chip) { c.SetDismiss(entfernen, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			c := NewChip(goldenFace(t), "clock")
			defer func() {
				if recover() == nil {
					t.Error("SetDismiss took a dismiss it cannot name or run")
				}
				if c.HasClass("dismissible") {
					t.Error("a refused dismiss showed the button")
				}
			}()
			set(c)
		})
	}
}

// nestedChipBox is a box holding a group chip whose content is a box of
// the members' chips, beside a loose chip.
func nestedChipBox(t *testing.T) (outer, inner *ChipBox, group *Chip) {
	t.Helper()
	outer = newChipBox(t, "loose")
	inner = newChipBox(t, "a", "b")
	group = NewChip(goldenFace(t), "group")
	group.SetLeading(NewSpacer(12, 12))
	group.SetContent(inner)
	outer.Append(group)
	arrangeTree(t, outer, 600, 200)
	return outer, inner, group
}

// A press on a chip in a box nested in a chip is that chip's own, so it
// drags rather than its group; a press on the nested box's own area is
// the box's, where a drop lands among the members.
func TestAChipNestedInAChipIsItsOwnDragHandle(t *testing.T) {
	outer, inner, group := nestedChipBox(t)
	a := inner.ChipAt(0).Bounds()
	if hit := outer.HitTest(Point{X: a.X + a.W/2, Y: a.Y + a.H/2}); hit != Widget(inner.ChipAt(0)) {
		t.Errorf("a press on a member went to %T, want the member", hit)
	}
	in := inner.Bounds()
	if hit := outer.HitTest(Point{X: in.X + in.W - 1, Y: in.Y + in.H - 1}); hit == Widget(group) || !inSubtree(hit, inner) {
		t.Errorf("a press on the members' box went to %T, want the box", hit)
	}
	lead := group.leading.(Boundser).Bounds()
	if hit := outer.HitTest(Point{X: lead.X + lead.W/2, Y: lead.Y + lead.H/2}); hit != Widget(group) {
		t.Errorf("a press on the group outside its members went to %T, want the group", hit)
	}
}

// A member dragged out of its group lands in the outer box, and a chip
// dragged in joins the members; each box reports its move.
func TestChipsMoveInAndOutOfANestedBox(t *testing.T) {
	outer, inner, _ := nestedChipBox(t)
	var heard []string
	outer.OnMoved = func(src *ChipBox, from, to int) {
		heard = append(heard, "outer")
		if src != inner || from != 1 || to != 0 {
			t.Errorf("out: moved from %d of %p to %d, want 1 of the members to 0", from, src, to)
		}
	}
	inner.OnMoved = func(src *ChipBox, from, to int) {
		heard = append(heard, "inner")
		if src != outer || from != 0 || to != 0 {
			t.Errorf("in: moved from %d of %p to %d, want 0 of the outer box to 0", from, src, to)
		}
	}
	dragChip(t, inner.ChipAt(1), outer, leftOf(outer.ChipAt(0)))
	if got := chipTexts(outer); len(got) != 3 || got[0] != "b" || len(chipTexts(inner)) != 1 {
		t.Fatalf("after the drag out the outer box holds %v, the members %v", got, chipTexts(inner))
	}
	arrangeTree(t, outer, 600, 200)
	dragChip(t, outer.ChipAt(0), inner, leftOf(inner.ChipAt(0)))
	if got := chipTexts(inner); len(got) != 2 || got[0] != "b" || len(chipTexts(outer)) != 2 {
		t.Errorf("after the drag in the members are %v, the outer box %v", got, chipTexts(outer))
	}
	if len(heard) != 2 || heard[0] != "outer" || heard[1] != "inner" {
		t.Errorf("the boxes heard %v", heard)
	}
}

// A chip never lands in a box inside itself, and a box whose Accepts
// refuses a chip neither takes its hover nor its drop.
func TestAChipBoxRefusesWhatItCannotHold(t *testing.T) {
	outer, inner, group := nestedChipBox(t)
	moved := 0
	inner.OnMoved = func(*ChipBox, int, int) { moved++ }
	dc := group.DragContent()
	data, err := dc.Bytes(chipMime)
	if err != nil {
		t.Fatal(err)
	}
	p := leftOf(inner.ChipAt(0))
	if inner.DragEnter(dc.Mimes, p) != "" {
		t.Error("the members' box took its own group")
	}
	inner.Drop(chipMime, data, p)
	dc.OnDone(0)
	if moved != 0 || outer.IndexOf(group) != 1 {
		t.Errorf("the group dropped into itself moved %d times, at %d of the outer box", moved, outer.IndexOf(group))
	}

	inner.Accepts = func(c *Chip) bool { return c.Text() != "loose" }
	dc = outer.ChipAt(0).DragContent()
	if data, err = dc.Bytes(chipMime); err != nil {
		t.Fatal(err)
	}
	if inner.DragEnter(dc.Mimes, p) != "" {
		t.Error("the members' box took a chip its Accepts refuses")
	}
	inner.Drop(chipMime, data, p)
	dc.OnDone(0)
	if moved != 0 || len(chipTexts(inner)) != 2 || chipTexts(outer)[0] != "loose" {
		t.Errorf("a refused chip moved: members %v, outer %v", chipTexts(inner), chipTexts(outer))
	}
	inner.Accepts = func(c *Chip) bool { return c.Text() == "loose" }
	dc = outer.ChipAt(0).DragContent()
	if inner.DragEnter(dc.Mimes, p) != chipMime {
		t.Error("the members' box refused a chip its Accepts allows")
	}
	inner.DragLeave()
	dc.OnDone(0)
}

// leftOf is a point on the left half of c, where a drop lands before it.
func leftOf(c *Chip) Point {
	r := c.Bounds()
	return Point{X: r.X + 1, Y: r.Y + r.H/2}
}

// A chip with parts appended below its line, a group card holding its
// members, centres its dismiss on that line, at the chip's end, not on
// the whole chip,
// and the parts below stay its drag handle and their own controls; a
// chip with nothing below keeps its dismiss centred on its text.
func TestAChipsDismissStandsOnItsLineAboveWhatIsBelow(t *testing.T) {
	face := goldenFace(t)
	head := NewSpacer(120, 32)
	c := NewChip(face, "sys")
	c.SetContent(head)
	members := newChipBox(t, "CPU", "RAM")
	c.AppendBelow(members)
	c.AppendBelow(NewSpacer(80, 24))
	c.SetDismiss(entfernen, func() {})
	arrangeTree(t, c, 300, 200)
	hb, db, mb := head.Bounds(), c.dismiss.Bounds(), members.Bounds()
	if got, want := db.Y+db.H/2, hb.Y+hb.H/2; abs(got-want) > 1 {
		t.Errorf("the dismiss %v centres at y %d, its line %v at %d", db, got, hb, want)
	}
	if db.X+db.W != mb.X+mb.W || hb.X+hb.W < db.X-c.row.Spacing()-1 {
		t.Errorf("the line %v and its dismiss %v do not run to the chip's end %d", hb, db, mb.X+mb.W)
	}
	if mb.Y < hb.Y+hb.H || mb.Y < db.Y+db.H {
		t.Errorf("the members %v do not stand under the line %v and the dismiss %v", mb, hb, db)
	}
	if hit := c.HitTest(Point{X: db.X + db.W/2, Y: db.Y + db.H/2}); hit != Widget(c.dismiss) {
		t.Errorf("the dismiss's press went to %T", hit)
	}
	if hit := c.HitTest(Point{X: mb.X + mb.W - 2, Y: mb.Y + mb.H - 2}); !chipBoxWithin(hit, c) {
		t.Errorf("a press on the members went to %T, want their box", hit)
	}

	plain := NewChip(face, "clock")
	plain.SetDismiss(entfernen, func() {})
	arrangeTree(t, plain, 200, 40)
	if lb, pb := plain.label.Bounds(), plain.dismiss.Bounds(); abs(pb.Y+pb.H/2-(lb.Y+lb.H/2)) > 1 {
		t.Errorf("a plain chip's dismiss %v is off its text %v", pb, lb)
	}
}
