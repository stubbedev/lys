package widget

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/icons/stock"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget/css"
)

// TestGoldenItemButtonGroup pins the item variants and sizes,
// and joined button groups - horizontal, nested with a separator, and
// vertical - in both palettes.
func TestGoldenItemButtonGroup(t *testing.T) {
	face := goldenFace(t)
	for _, tc := range []struct {
		name string
		th   *Theme
	}{{"dark", DarkTheme()}, {"light", LightTheme()}} {
		t.Run(tc.name, func(t *testing.T) {
			SetTheme(tc.th)
			defer SetTheme(nil)
			button := func(text string) *Button {
				b := NewButton(NewLabel(TextFace{Font: face, Px: 14}, text, 0), 0, 0)
				b.AddClass(css.Outline)
				return b
			}
			col := NewBox(Column, 12, 0)
			for _, v := range []ItemVariant{ItemDefault, ItemOutline, ItemMuted} {
				it := NewItem(face, "Basic Item", "A simple item with title and description.")
				it.SetMedia(NewSymbol(SymbolSearch, 16), MediaTile)
				it.AddAction(button("Action"))
				it.SetVariant(v)
				col.Append(it, false)
			}
			small := NewItem(face, "Your profile has been verified.", "")
			small.SetVariant(ItemOutline)
			small.SetSmall(true)
			col.Append(small, false)
			row := NewBox(Row, 16, 0)
			row.AppendAligned(NewButtonGroup(button("Archive"), button("Report"), button("Snooze")), false, AlignStart)
			nested := NewButtonGroup(button("Copy"), NewSeparator(Vertical), button("Paste"))
			row.AppendAligned(NewButtonGroup(nested, NewButtonGroup(button("More"))), false, AlignStart)
			vertical := NewButtonGroup(button("Top"), button("Middle"), button("Bottom"))
			vertical.SetVertical(true)
			row.AppendAligned(vertical, false, AlignStart)
			col.Append(row, false)
			NewGolden(t, col, "item-"+tc.name, goldenTheme(tc.th), goldenFrame(640, 470))
		})
	}
}

// An ItemGroup puts one separator between consecutive items and none
// around them (#265).
func TestItemGroupSeparators(t *testing.T) {
	face := goldenFace(t)
	g := NewItemGroup(NewItem(face, "ada", "ada@example.com"), NewItem(face, "maxleiter", "maxleiter@example.com"))
	g.Append(NewItem(face, "evilrabbit", "evilrabbit@example.com"))
	kids := g.box.Children()
	seps := 0
	for i, k := range kids {
		_, isSep := k.(*Separator)
		if isSep != (i%2 == 1) {
			t.Fatalf("child %d is %T, want items and separators alternating", i, k)
		}
		if isSep {
			seps++
		}
	}
	if len(kids) != 5 || seps != 2 {
		t.Errorf("%d children with %d separators, want 3 items and 2 separators", len(kids), seps)
	}
}

func TestGoldenItemGroup(t *testing.T) {
	face := goldenFace(t)
	for _, shot := range bothPalettes("itemgroup") {
		g := NewItemGroup(
			NewItem(face, "ada", "ada@example.com"),
			NewItem(face, "maxleiter", "maxleiter@example.com"),
			NewItem(face, "evilrabbit", "evilrabbit@example.com"),
		)
		NewGolden(t, g, shot.name, goldenTheme(shot.th), goldenFrame(320, 250))
	}
}

// An item's text updates in place, an empty description hiding its
// line, and an activatable item fires on a click outside its actions
// and on Enter, while a plain one takes no focus (#270).
func TestItemLive(t *testing.T) {
	face := goldenFace(t)
	it := NewItem(face, "Headphones", "")
	if IsVisible(it.desc) {
		t.Error("an empty description shows its line")
	}
	it.SetTitle("Speakers")
	it.SetDescription("Connecting…")
	if it.title.Text() != "Speakers" || it.desc.Text() != "Connecting…" || !IsVisible(it.desc) {
		t.Errorf("after the setters: %q / %q visible %v", it.title.Text(), it.desc.Text(), IsVisible(it.desc))
	}
	it.SetDescription("")
	if IsVisible(it.desc) {
		t.Error("clearing the description kept its line")
	}

	if isFocusable(it) {
		t.Error("a plain item takes the focus")
	}
	fired := 0
	it.SetOnActivate(func() { fired++ })
	action := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "Forget", 0), 0, 0)
	clicked := 0
	action.OnClick = func() { clicked++ }
	it.AddAction(action)
	arrangeTree(t, it, 400, 80)
	if !isFocusable(it) {
		t.Error("an activatable item takes no focus")
	}
	b := it.Bounds()
	if hit := it.HitTest(Point{X: b.X + 20, Y: b.Y + b.H/2}); hit != Widget(it) {
		t.Errorf("a click on the text hits %T, want the item", hit)
	}
	ab := action.Bounds()
	if hit := it.HitTest(Point{X: ab.X + ab.W/2, Y: ab.Y + ab.H/2}); hit != Widget(action) {
		t.Errorf("a click on the action hits %T, want the action", hit)
	}
	it.ClickAt(Point{})
	it.KeyAction(KeyEnter, 0)
	if fired != 2 {
		t.Errorf("activations %d, want the click and Enter", fired)
	}
}

// A click on an activatable item's decorative action, such as a
// chevron icon, activates the item, while a click on an action button
// runs the button alone; a plain item's actions keep their own hits.
func TestAnItemsDecorativeActionActivatesIt(t *testing.T) {
	face := goldenFace(t)
	it := NewItem(face, "Output", "")
	activations, clicks := 0, 0
	it.SetOnActivate(func() { activations++ })
	button := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "Mute", 0), 0, 0)
	button.OnClick = func() { clicks++ }
	chevron := NewThemeIcon(stock.PanEnd, 16)
	it.AddAction(button)
	it.AddAction(chevron)
	arrangeTree(t, it, 400, 80)
	if b := chevron.Bounds(); b.W == 0 || b.H == 0 {
		t.Fatalf("the chevron has no area: %+v", b)
	}
	r := &Router{Root: it}

	clickAt(r, chevron)
	if activations != 1 || clicks != 0 {
		t.Errorf("a click on the chevron: activations %d, button clicks %d, want the item alone", activations, clicks)
	}
	clickAt(r, button)
	if clicks != 1 || activations != 1 {
		t.Errorf("a click on the button: button clicks %d, activations %d, want the button alone", clicks, activations)
	}

	plain := NewItem(face, "Output", "")
	icon := NewThemeIcon(stock.PanEnd, 16)
	plain.AddAction(icon)
	arrangeTree(t, plain, 400, 80)
	ib := icon.Bounds()
	if hit := plain.HitTest(Point{X: ib.X + ib.W/2, Y: ib.Y + ib.H/2}); hit != Widget(icon) {
		t.Errorf("a plain item's icon action hits %T, want the icon", hit)
	}
}

// A button under an activatable item's line, as the mail dropdown puts
// a message's actions under its text, runs alone when clicked, while a
// decorative part there activates the item: Quick Look on a peeked
// message opened the message instead.
func TestAnItemsButtonBelowRunsAloneWhenClicked(t *testing.T) {
	face := goldenFace(t)
	it := NewItem(face, "Ada", "Minutes")
	activations, clicks := 0, 0
	it.SetOnActivate(func() { activations++ })
	button := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "Quick Look", 0), 0, 0)
	button.OnClick = func() { clicks++ }
	icon := NewThemeIcon(stock.PanEnd, 16)
	below := NewBox(Row, 4, 0)
	below.Append(button, false)
	below.Append(icon, false)
	it.AddBelow(below)
	arrangeTree(t, it, 400, 120)
	r := &Router{Root: it}

	clickAt(r, button)
	if clicks != 1 || activations != 0 {
		t.Errorf("a click on the button below: button clicks %d, activations %d, want the button alone", clicks, activations)
	}
	clickAt(r, icon)
	if activations != 1 || clicks != 1 {
		t.Errorf("a click on the icon below: activations %d, button clicks %d, want the item alone", activations, clicks)
	}
}

// An activatable item's action that takes a press and its drag but no
// click, as a slider does, hears its press, and the item does not
// activate.
func TestAnItemsPressableActionKeepsItsPress(t *testing.T) {
	face := goldenFace(t)
	it := NewItem(face, "Volume", "")
	activations := 0
	it.SetOnActivate(func() { activations++ })
	knob := &pressCounter{sz: Size{W: 40, H: 16}}
	it.AddAction(knob)
	arrangeTree(t, it, 400, 80)
	clickAt(&Router{Root: it}, knob)
	if knob.presses != 1 || activations != 0 {
		t.Errorf("a click on the pressable action: presses %d, activations %d, want the action alone", knob.presses, activations)
	}
}

// Removing an item from a group drops the separator beside it, wherever
// the item sits, and Clear empties it.
func TestItemGroupRemove(t *testing.T) {
	face := goldenFace(t)
	items := []*Item{NewItem(face, "a", ""), NewItem(face, "b", ""), NewItem(face, "c", ""), NewItem(face, "d", "")}
	g := NewItemGroup()
	for _, it := range items {
		g.Append(it)
	}
	check := func(want ...*Item) {
		t.Helper()
		kids := g.box.Children()
		if len(kids) != 2*len(want)-1 {
			t.Fatalf("%d children for %d items", len(kids), len(want))
		}
		for i, k := range kids {
			if i%2 == 1 {
				if _, ok := k.(*Separator); !ok {
					t.Fatalf("child %d is %T, want a separator", i, k)
				}
				continue
			}
			if k != Widget(want[i/2]) {
				t.Fatalf("child %d is the wrong item", i)
			}
		}
	}
	if !g.Remove(items[1]) {
		t.Fatal("Remove of a member reported false")
	}
	check(items[0], items[2], items[3])
	g.Remove(items[0])
	check(items[2], items[3])
	g.Remove(items[3])
	check(items[2])
	if g.Remove(items[1]) {
		t.Error("removing a non-member reported true")
	}
	g.Clear()
	g.Append(items[0])
	check(items[0])
}

// The composites' text follows the root font size, their parts sized
// in rem, and a stylesheet part rule still wins (#270, #271).
func TestCompositeTextFollowsTheRootSize(t *testing.T) {
	face := goldenFace(t)
	t.Cleanup(func() { SetRootFontSize(16) })
	px := func(l *Label) float64 { _, p := l.effStyle(); return p }
	it := NewItem(face, "Speakers", "Connected")
	sp := NewStatusPage(face, "", "No devices", "Turn Bluetooth on")
	arrangeTree(t, it, 400, 100)
	arrangeTree(t, sp, 400, 300)
	if px(it.title) != 14 || px(sp.title) != 18 {
		t.Fatalf("defaults: item title %v, status title %v; want 14 and 18", px(it.title), px(sp.title))
	}
	SetRootFontSize(20)
	arrangeTree(t, it, 400, 100)
	arrangeTree(t, sp, 400, 300)
	if px(it.title) != 17.5 || px(it.desc) != 17.5 || px(sp.title) != 22.5 || px(sp.desc) != 17.5 {
		t.Errorf("at a 20px root: item %v/%v, status %v/%v; want 17.5/17.5 and 22.5/17.5", px(it.title), px(it.desc), px(sp.title), px(sp.desc))
	}
	loadCSS(t, `item .title { font-size: 30px; }`)
	arrangeTree(t, it, 400, 100)
	if px(it.title) != 30 {
		t.Errorf("a part rule gave the title %v, want 30", px(it.title))
	}
}

// An ellipsizing item gives up its width down to the ellipsis instead
// of its longest token, so a narrow row keeps its actions inside.
func TestItemEllipsize(t *testing.T) {
	face := goldenFace(t)
	it := NewItem(face, "WH-1000XM4-WIRELESS-NOISE-CANCELLING", "00:1B:66:A2:5C:3F:00:1B:66:A2")
	it.AddAction(NewButton(NewLabel(TextFace{Font: face, Px: 14}, "Connect", 0), 0, 0))
	wrapped := minWidth(it)
	it.SetEllipsize(true)
	if got := minWidth(it); got >= wrapped {
		t.Errorf("ellipsizing item's minimum %d, not below the wrapping one's %d", got, wrapped)
	}
}

// A separator shows only between two shown items: hiding an item
// takes its separator with it, at the end, the start or the middle,
// as a GTK boxed list does. The separator stayed, a hairline at the
// card's edge under the last shown item (lys-shell's report).
func TestItemGroupSeparatorsFollowShownItems(t *testing.T) {
	face := testFace(t)
	a, b, c := NewItem(face, "a", ""), NewItem(face, "b", ""), NewItem(face, "c", "")
	g := NewItemGroup(a, b, c)
	shown := func() []bool {
		arrangeTree(t, g, 300, 300)
		var seps []bool
		for _, k := range g.box.Children() {
			if s, ok := k.(*Separator); ok {
				seps = append(seps, s.Visible())
			}
		}
		return seps
	}
	for _, tc := range []struct {
		hide []*Item
		want []bool
	}{
		{nil, []bool{true, true}},
		{[]*Item{c}, []bool{true, false}},
		{[]*Item{a}, []bool{false, true}},
		{[]*Item{b}, []bool{false, true}},
		{[]*Item{a, b}, []bool{false, false}},
	} {
		for _, it := range []*Item{a, b, c} {
			it.SetVisible(!slices.Contains(tc.hide, it))
		}
		if got := shown(); !slices.Equal(got, tc.want) {
			t.Errorf("hiding %d items: separators shown %v, want %v", len(tc.hide), got, tc.want)
		}
	}
}

// layOutItems lays group out w wide.
func layOutItems(g Widget, w int) {
	con := Size{W: w, H: 2000}
	SizeWithin(g, con)
	g.Arrange(render.Rect{W: w, H: SizeWithin(g, con).H})
}

// The column controls of one ItemGroup start and end at one x, an
// empty dropdown as wide as the rest; a natural control keeps its width
// at the column's end, and a wide control takes the row's full width
// under the text instead of the column.
func TestItemGroupControlsShareOneColumn(t *testing.T) {
	face := chromeFace(t)
	short := NewDropdown(TextFace{Font: face, Px: 14}, []string{"On"}, 0)
	long := NewDropdown(TextFace{Font: face, Px: 14}, []string{"Inherit (default)", "A much longer choice than the rest"}, 0)
	empty := NewDropdown(TextFace{Font: face, Px: 14}, nil, 0)
	spin := NewSpinButton(TextFace{Font: face, Px: 14}, 0, 0, 10, 1, 0)
	sw := NewSwitch(false)
	wide := NewEntry(TextFace{Font: face, Px: 14}, 0)
	g := NewItemGroup()
	var items []*Item
	for i, c := range []struct {
		w   Widget
		fit ItemControlFit
	}{{short, ItemControlColumn}, {long, ItemControlColumn}, {empty, ItemControlColumn}, {spin, ItemControlColumn}, {sw, ItemControlNatural}, {wide, ItemControlWide}} {
		it := NewItem(face, "Setting", "")
		if i == 1 {
			it.AddAction(NewButton(NewLabel(TextFace{Font: face, Px: 14}, "Reset", 0), 0, 0))
		}
		it.SetControl(c.w, c.fit)
		g.Append(it)
		items = append(items, it)
	}
	layOutItems(g, 700)
	ref := long.Bounds()
	for _, c := range []Boundser{short, empty, spin} {
		if b := c.Bounds(); b.X != ref.X || b.W != ref.W {
			t.Errorf("%T spans x %d..%d, want the column's %d..%d", c, b.X, b.X+b.W, ref.X, ref.X+ref.W)
		}
	}
	if s := sw.Bounds(); s.X+s.W != ref.X+ref.W || s.W >= ref.W {
		t.Errorf("the switch spans x %d..%d, want its own width ending at the column's %d", s.X, s.X+s.W, ref.X+ref.W)
	}
	line, w := items[5].line.Bounds(), wide.Bounds()
	if w.X != line.X || w.W != line.W || w.Y < line.Y+line.H {
		t.Errorf("the wide entry is at %v, want the full width %d..%d under the line ending at y=%d", w, line.X, line.X+line.W, line.Y+line.H)
	}
	if ref.W == SizeWithin(wide, Size{W: 700, H: 100}).W {
		t.Error("the wide entry set the column's width")
	}
}

// A trailing action sits outside the column: the column controls of a
// group start and end at one x whether or not their item has one, and
// keep doing so once it hides or goes; a natural control keeps the
// row's end.
func TestItemTrailingActionsSitOutsideTheColumn(t *testing.T) {
	face := chromeFace(t)
	plain := NewEntry(TextFace{Font: face, Px: 14}, 0)
	revealed := NewEntry(TextFace{Font: face, Px: 14}, 0)
	sw := NewSwitch(false)
	reveal := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "Show", 0), 0, 0)
	g := NewItemGroup()
	a, b, c := NewItem(face, "Password", ""), NewItem(face, "Confirm", ""), NewItem(face, "Remember", "")
	a.SetControl(revealed, ItemControlColumn)
	a.AddTrailing(reveal)
	b.SetControl(plain, ItemControlColumn)
	c.SetControl(sw, ItemControlNatural)
	g.Append(a)
	g.Append(b)
	g.Append(c)
	layOutItems(g, 700)
	r, p := revealed.Bounds(), plain.Bounds()
	if r.X != p.X || r.W != p.W {
		t.Errorf("the entry with a trailing action spans x %d..%d, the one without %d..%d", r.X, r.X+r.W, p.X, p.X+p.W)
	}
	if rv := reveal.Bounds(); rv.X < r.X+r.W {
		t.Errorf("the trailing action at x %d starts inside the column ending at %d", rv.X, r.X+r.W)
	}
	line := a.line.Bounds()
	if s, rv := sw.Bounds(), reveal.Bounds(); s.X+s.W != line.X+line.W || rv.X+rv.W != line.X+line.W {
		t.Errorf("the switch ends at %d and the trailing action at %d, want both at the row's end %d", s.X+s.W, rv.X+rv.W, line.X+line.W)
	}
	reveal.SetVisible(false)
	layOutItems(g, 700)
	if r, p := revealed.Bounds(), plain.Bounds(); r.X != p.X || r.W != p.W || r.X+r.W != line.X+line.W {
		t.Errorf("with the action hidden the entries span x %d..%d and %d..%d, want both to end at the row's end %d", r.X, r.X+r.W, p.X, p.X+p.W, line.X+line.W)
	}
	reveal.SetVisible(true)
	layOutItems(g, 700)
	g.Remove(a)
	layOutItems(g, 700)
	if p := plain.Bounds(); p.X+p.W != line.X+line.W {
		t.Errorf("after the row with the action left, the entry ends at %d, want the row's end %d", p.X+p.W, line.X+line.W)
	}
}

// Outside a group a column control is at least ItemColumnWidth wide,
// and an item leaving its group leaves the group's column too.
func TestItemColumnFloorsAndFollowsItsGroup(t *testing.T) {
	face := chromeFace(t)
	empty := NewDropdown(TextFace{Font: face, Px: 14}, nil, 0)
	alone := NewItem(face, "Device", "")
	alone.SetControl(empty, ItemControlColumn)
	layOutItems(alone, 600)
	if w := empty.Bounds().W; w != ItemColumnWidth() {
		t.Errorf("a lone empty dropdown is %dpx wide, want the column's %d", w, ItemColumnWidth())
	}
	small := NewDropdown(TextFace{Font: face, Px: 14}, nil, 0)
	big := NewDropdown(TextFace{Font: face, Px: 14}, []string{"A choice far wider than the narrowest column is"}, 0)
	g := NewItemGroup()
	a, b := NewItem(face, "A", ""), NewItem(face, "B", "")
	a.SetControl(small, ItemControlColumn)
	b.SetControl(big, ItemControlColumn)
	g.Append(a)
	g.Append(b)
	layOutItems(g, 900)
	if small.Bounds().W != big.Bounds().W || small.Bounds().W <= ItemColumnWidth() {
		t.Fatalf("widths %d and %d, want both the wide dropdown's", small.Bounds().W, big.Bounds().W)
	}
	g.Remove(b)
	layOutItems(g, 900)
	if w := small.Bounds().W; w != ItemColumnWidth() {
		t.Errorf("after the wide row left, the column is %dpx, want %d", w, ItemColumnWidth())
	}
}

// An item wrapped in a context menu shares its group's columns as the
// item alone does, trailing action included, and leaves them when the
// menu leaves the group.
func TestAnItemInAContextMenuKeepsItsGroupsColumns(t *testing.T) {
	face := chromeFace(t)
	small := NewDropdown(TextFace{Font: face, Px: 14}, nil, 0)
	big := NewDropdown(TextFace{Font: face, Px: 14}, []string{"A choice far wider than the narrowest column is"}, 0)
	g := NewItemGroup()
	a, b := NewItem(face, "A", ""), NewItem(face, "B", "")
	a.SetControl(small, ItemControlColumn)
	b.SetControl(big, ItemControlColumn)
	b.AddTrailing(NewButton(NewLabel(TextFace{Font: face, Px: 14}, "Show", 0), 0, 0))
	wrapped := NewContextMenu(face, b, MenuItem{Label: "Copy", OnClick: func() {}})
	g.Append(a)
	g.Append(wrapped)
	layOutItems(g, 900)
	if s, l := small.Bounds(), big.Bounds(); s.X != l.X || s.W != l.W || s.W <= ItemColumnWidth() {
		t.Fatalf("the plain item's column spans x %d..%d, the wrapped one's %d..%d", s.X, s.X+s.W, l.X, l.X+l.W)
	}
	g.Remove(wrapped)
	layOutItems(g, 900)
	if w := small.Bounds().W; w != ItemColumnWidth() {
		t.Errorf("after the wrapped row left, the column is %dpx, want %d", w, ItemColumnWidth())
	}
}

// A description capped at two lines wraps to two rows at most, ends in
// an ellipsis and carries its whole text as a tooltip; uncapped it wraps
// to every row it needs, with no tooltip.
func TestItemLinesCapTheDescription(t *testing.T) {
	face := chromeFace(t)
	text := strings.Repeat("A description long enough to wrap across many rows. ", 8)
	rows := func(it *Item) int {
		layOutItems(it, 360)
		row := it.desc.Measure(Column, it.desc.Bounds().W).Nat
		one := NewLabel(TextFace{Font: face, Px: 14}, "x", 0).Measure(Column, Unknown).Nat
		return (row + one/2) / one
	}
	capped := NewItem(face, "Title", text)
	capped.SetLines(1, 2)
	if n := rows(capped); n != 2 {
		t.Errorf("the capped description takes %d rows, want 2", n)
	}
	if capped.desc.TooltipText() != text {
		t.Errorf("the capped description's tooltip is %q", capped.desc.TooltipText())
	}
	capped.SetDescription("short")
	if capped.desc.TooltipText() != "short" {
		t.Errorf("the tooltip did not follow the new description: %q", capped.desc.TooltipText())
	}
	free := NewItem(face, "Title", text)
	if n := rows(free); n <= 2 {
		t.Errorf("the uncapped description takes %d rows, want more than 2", n)
	}
	if free.desc.TooltipText() != "" {
		t.Errorf("the uncapped description has the tooltip %q", free.desc.TooltipText())
	}
}

// The readings of one ItemGroup's controls share the widest one's
// width, so the tracks before them end at one x, the readings of one
// control among them; a reading outside an item keeps its own width,
// and an item leaving the group leaves its width too.
func TestItemValuesShareOneWidthAcrossTheirGroup(t *testing.T) {
	face := chromeFace(t)
	reading := func(text string) (*ItemValue, *Slider, *Box) {
		v := NewItemValue(NewLabel(TextFace{Font: face, Px: 14}, text, 0))
		s := NewSlider(0, 1, 0, 0)
		b := NewBox(Row, 8, 0)
		b.Append(s, false)
		b.Append(v, false)
		return v, s, b
	}
	short, shortTrack, shortCtl := reading("2")
	long, longTrack, longCtl := reading("1000 ms")
	pairA, pairATrack, pairACtl := reading("5")
	pairB, _, pairBCtl := reading("50")
	pair := NewBox(Column, 8, 0)
	pair.Append(pairACtl, false)
	pair.Append(pairBCtl, false)
	g := NewItemGroup()
	var items []*Item
	for _, ctl := range []Widget{shortCtl, longCtl, pair} {
		it := NewItem(face, "Setting", "")
		it.SetControl(ctl, ItemControlNatural)
		g.Append(it)
		items = append(items, it)
	}
	layOutItems(g, 700)
	want := SizeWithin(NewLabel(TextFace{Font: face, Px: 14}, "1000 ms", 0), Size{W: 700, H: 100}).W
	for name, v := range map[string]*ItemValue{"2": short, "1000 ms": long, "5": pairA, "50": pairB} {
		if w := v.Bounds().W; w != want {
			t.Errorf("the reading %s is %dpx wide, want the widest reading's %d", name, w, want)
		}
	}
	end := func(s *Slider) int { return s.Bounds().X + s.Bounds().W }
	if end(shortTrack) != end(longTrack) || end(pairATrack) != end(longTrack) {
		t.Errorf("tracks end at x %d, %d and %d, want one x", end(shortTrack), end(longTrack), end(pairATrack))
	}

	loose, _, looseCtl := reading("2")
	layOutItems(looseCtl, 400)
	if w, own := loose.Bounds().W, SizeWithin(NewLabel(TextFace{Font: face, Px: 14}, "2", 0), Size{W: 400, H: 100}).W; w != own {
		t.Errorf("a reading outside an item is %dpx wide, want its own %d", w, own)
	}

	g.Remove(items[1])
	layOutItems(g, 700)
	if w, two := short.Bounds().W, SizeWithin(NewLabel(TextFace{Font: face, Px: 14}, "50", 0), Size{W: 700, H: 100}).W; w != two {
		t.Errorf("after the widest reading's row left, a reading is %dpx wide, want the widest left's %d", w, two)
	}
	items[0].SetControl(nil, ItemControlNatural)
	layOutItems(g, 700)
	if w, own := pairA.Bounds().W, SizeWithin(NewLabel(TextFace{Font: face, Px: 14}, "50", 0), Size{W: 700, H: 100}).W; w != own {
		t.Errorf("after a control left, the pair's reading is %dpx wide, want %d", w, own)
	}
}

// An Item's media and actions stand centred on its title and
// description: a detail shown under them leaves them where they were,
// beside the head rather than centred on the whole block (#265).
func TestAnItemsDetailLeavesItsMediaAndActionsBesideTheHead(t *testing.T) {
	face := testFace(t)
	it := NewItem(face, "The permission store cannot be read", "Who uses the microphone")
	icon := NewSpacer(16, 16)
	it.SetMedia(icon, MediaTile)
	action := NewSpacer(24, 24)
	it.AddAction(action)
	detail := NewLabel(TextFace{Font: face, Px: 14}, "line one\nline two\nline three\nline four", 0)
	detail.SetVisible(false)
	it.AddDetail(detail)
	lay := func() (media, act render.Rect) {
		h := SizeWithin(it, Size{W: 400, H: 1000}).H
		it.Arrange(render.Rect{W: 400, H: h})
		return icon.Bounds(), action.Bounds()
	}
	media, act := lay()
	head := it.title.Bounds().Union(it.desc.Bounds())
	if c := head.Y + head.H/2; abs(act.Y+act.H/2-c) > 1 || abs(media.Y+media.H/2-c) > 1 {
		t.Fatalf("collapsed: media %v, action %v, want both centred on the head %v", media, act, head)
	}
	detail.SetVisible(true)
	openMedia, openAct := lay()
	if openMedia != media || openAct != act {
		t.Errorf("with the detail shown the media moved %v -> %v and the action %v -> %v", media, openMedia, act, openAct)
	}
	if d := detail.Bounds(); d.H == 0 || d.Y < head.Y+head.H {
		t.Fatalf("the detail %v did not open under the head %v", d, head)
	}
}

// An Item's title and description wrap pretty: a description never
// ends in a lone word its width can avoid (#292).
func TestAnItemsTextWrapsPretty(t *testing.T) {
	it := NewItem(testFace(t), "Title", "Description")
	if !it.title.pretty || !it.desc.pretty {
		t.Errorf("title pretty %v, description pretty %v; want both", it.title.pretty, it.desc.pretty)
	}
}

// ItemGroups sharing ItemWidths share their control column, so the
// tracks of two cards start at one x, while each card's readings keep
// their own card's width beside their tracks, not the page's widest; a
// group leaving the widths takes its own column again (#262, #354).
func TestItemGroupsSharingWidthsLineUpAcrossCards(t *testing.T) {
	face := chromeFace(t)
	card := func(text string, title string) (*ItemGroup, *ItemValue, *Slider) {
		v := NewItemValue(NewLabel(TextFace{Font: face, Px: 14}, text, 0))
		s := NewSlider(0, 1, 0, 0)
		b := NewBox(Row, 8, 0)
		b.Append(s, true)
		b.Append(v, false)
		it := NewItem(face, title, "")
		it.SetControl(b, ItemControlColumn)
		return NewItemGroup(it), v, s
	}
	shortCard, short, shortTrack := card("42 px", "Icon size")
	longCard, long, longTrack := card("1000000 ms", "A much longer setting title")
	page := NewBox(Column, 8, 0)
	page.Append(shortCard, false)
	page.Append(longCard, false)
	widths := NewItemWidths()
	shortCard.SetWidths(widths)
	longCard.SetWidths(widths)
	layOutItems(page, 700)
	if shortTrack.Bounds().X != longTrack.Bounds().X {
		t.Errorf("shared: tracks start at x %d and %d, want one x", shortTrack.Bounds().X, longTrack.Bounds().X)
	}
	own := SizeWithin(NewLabel(TextFace{Font: face, Px: 14}, "42 px", 0), Size{W: 700, H: 100}).W
	if short.Bounds().W != own || short.Bounds().W >= long.Bounds().W {
		t.Errorf("shared: readings %d and %dpx wide, want the short one its own %d", short.Bounds().W, long.Bounds().W, own)
	}
	if gap := short.Bounds().X - (shortTrack.Bounds().X + shortTrack.Bounds().W); gap > 8 {
		t.Errorf("the short reading stands %dpx off its track, want it beside", gap)
	}
	shortCard.SetWidths(nil)
	layOutItems(page, 700)
	if shortTrack.Bounds().X == longTrack.Bounds().X {
		t.Errorf("a card that left the widths still starts its track at the other card's x %d", shortTrack.Bounds().X)
	}
}

const itemLongDescription = "Applies to every window that asks for it and to the ones that never do, until a rule of its own says otherwise for that window alone"

// A long description runs around an item's actions: its rows beside
// them break short of them, the rows below them take the line's width
// from the text's start, under the actions column, and the title and
// the actions stay where they were; with no actions it wraps at that
// width throughout (#292).
func TestAnItemsDescriptionRunsUnderItsActions(t *testing.T) {
	face := testFace(t)
	it := NewItem(face, "Window rules", itemLongDescription)
	action := NewSpacer(60, 36)
	it.AddAction(action)
	const w = 280
	layOutItems(it, w)
	title, desc, act := it.title.Bounds(), it.desc.Bounds(), action.Bounds()
	full := it.line.Bounds().X + it.line.Bounds().W - title.X
	if desc.X != title.X || desc.W != full {
		t.Fatalf("description %v, want it from the title's x %d across the line's %dpx", desc, title.X, full)
	}
	rows := it.desc.wrapped(float64(desc.W))
	lh := it.desc.lineBox(it.desc.style(it.desc))
	under := 0
	for i, row := range rows {
		adv := int(face.Shape(row, 14).Advance())
		top := desc.Y + i*lh
		if top < act.Y+act.H {
			if desc.X+adv > act.X {
				t.Errorf("row %d %q beside the actions runs to x=%d, past their start %d", i, row, desc.X+adv, act.X)
			}
			continue
		}
		if desc.X+adv > act.X {
			under++
		}
	}
	if under == 0 {
		t.Fatalf("no row of %q runs under the actions (x=%d, ending at y=%d)", rows, act.X, act.Y+act.H)
	}
	if title.X+title.W > act.X {
		t.Errorf("title %v runs into the actions at x=%d", title, act.X)
	}

	bare := NewItem(face, "Window rules", itemLongDescription)
	layOutItems(bare, w)
	plain := NewLabel(TextFace{Font: face, Px: 14}, itemLongDescription, 0)
	plain.SetWrap(true)
	plain.SetPrettyWrap(true)
	if got, want := bare.desc.wrapped(float64(bare.desc.Bounds().W)), plain.wrapped(float64(bare.desc.Bounds().W)); !slices.Equal(got, want) {
		t.Errorf("without actions the rows are %q, want the plain %q", got, want)
	}
}

func TestGoldenItemDescriptionUnderActions(t *testing.T) {
	face := goldenFace(t)
	for _, shot := range bothPalettes("item-flow") {
		g := NewItemGroup()
		for _, desc := range []string{"Short description", itemLongDescription} {
			it := NewItem(face, "Window rules", desc)
			sw := NewSwitch(true)
			it.SetControl(sw, ItemControlNatural)
			g.Append(it)
		}
		NewGolden(t, g, shot.name, goldenTheme(shot.th), goldenFrame(420, 230))
	}
}

// A badge a little taller than the title's row of text, appearing on
// the title's line, leaves the item as tall as before, the badge
// standing over the gaps around the line (#362).
func TestATitleBadgeDoesNotGrowItsItem(t *testing.T) {
	face := testFace(t)
	it := NewItem(face, "Icon size", "Size of each app's icon")
	badge := NewBadge(face, "custom")
	it.AddTitleSuffix(badge)
	badge.SetVisible(false)
	height := func() int { return SizeWithin(it, Size{W: 500, H: 1000}).H }
	before := height()
	badge.SetVisible(true)
	if after := height(); after != before {
		t.Errorf("the item grew from %d to %dpx when its badge appeared", before, after)
	}
	layOutItems(it, 500)
	title, b := it.title.Bounds(), badge.Bounds()
	if c, bc := title.Y+title.H/2, b.Y+b.H/2; c-bc > 1 || bc-c > 1 {
		t.Errorf("badge centred at y=%d, the title at %d", bc, c)
	}
	if b.H <= title.H {
		t.Fatalf("badge %dpx, title %dpx: the case under test needs the badge taller", b.H, title.H)
	}
}

// A title and a four-segment control that do not fit side by side in a
// 760 px window wrap the control under the title, from its start,
// instead of cutting the title, whether the title wraps or is capped at
// one row; with the room for both, the control stays beside it at the
// row's end (#403).
func TestAnItemWrapsAControlThatWouldCutItsTitle(t *testing.T) {
	face := testFace(t)
	segment := func(text string) Widget { return NewLabel(TextFace{Font: face, Px: 14}, text, 0) }
	whole := func(l *Label) int { return SizeWithin(l, Size{W: 1 << 20, H: 1 << 20}).W }
	for _, titleRows := range []int{0, 1} {
		lay := func(width int) (*Item, *ToggleGroup) {
			it := NewItem(face, "Sorting", "")
			it.SetLines(titleRows, 0)
			control := NewToggleGroup(segment("Name"), segment("Modified"), segment("Accessed"), segment("Size"))
			it.SetControl(control, ItemControlNatural)
			win := NewBox(Row, 0, 0)
			win.Append(NewSpacer(itemWrapSidebar, 1), false)
			win.Append(NewItemGroup(it), true)
			layOutItems(win, width)
			return it, control
		}

		const width = 760
		it, control := lay(width)
		title, seg, line := it.title.Bounds(), control.Bounds(), it.line.Bounds()
		if need := measureChild(it.line, control, Row, Unknown).Min + itemLineGap + whole(it.title); need <= width-itemWrapSidebar {
			t.Fatalf("the window leaves the item %dpx, room for the title and the control's %dpx: the case under test needs less", width-itemWrapSidebar, need)
		}
		if title.W < whole(it.title) {
			t.Errorf("title capped at %d rows: cut to %dpx of %dpx beside the control", titleRows, title.W, whole(it.title))
		}
		if seg.Y < title.Y+title.H || seg.X != title.X {
			t.Errorf("title capped at %d rows: the control %v does not wrap under the title %v from its start", titleRows, seg, title)
		}
		if line.X+line.W > width || seg.X+seg.W > line.X+line.W || seg.Y+seg.H > line.Y+line.H {
			t.Errorf("title capped at %d rows: the wrapped control %v runs out of the line %v or the line out of the %dpx window", titleRows, seg, line, width)
		}

		it, control = lay(1400)
		title, seg, line = it.title.Bounds(), control.Bounds(), it.line.Bounds()
		if seg.Y >= title.Y+title.H || seg.X+seg.W != line.X+line.W || title.X+title.W > seg.X {
			t.Errorf("title capped at %d rows: with room for both the control %v does not stand beside the title %v at the line's end %d", titleRows, seg, title, line.X+line.W)
		}
	}
}

// A one-line title that ends in an ellipsis (SetEllipsize) gives its
// room up to a badge beside it: a branch name too long for the row is
// cut, and the badge stays beside it on the title's line, at the row's
// end, where it would otherwise wrap under the title.
func TestAnEllipsizedTitleKeepsItsBadgeBesideIt(t *testing.T) {
	face := testFace(t)
	it := NewItem(face, "feature/KON-14532-extract-extension-map-values-from-the-importer", "")
	it.SetSmall(true)
	it.SetEllipsize(true)
	badge := NewBadge(face, "preparing")
	it.AddAction(badge)
	whole := SizeWithin(it.title, Size{W: 1 << 20, H: 1 << 20}).W
	const width = 360
	if whole+itemLineGap+SizeWithin(badge, Size{W: 1 << 20, H: 1 << 20}).W <= width {
		t.Fatalf("a %dpx title fits beside the badge in %dpx: the case under test needs it not to", whole, width)
	}
	win := NewBox(Row, 0, 0)
	win.Append(NewItemGroup(it), true)
	layOutItems(win, width)
	title, b, line := it.title.Bounds(), badge.Bounds(), it.line.Bounds()
	if b.Y >= title.Y+title.H || b.Y+b.H <= title.Y {
		t.Errorf("the badge %v left the title's line %v", b, title)
	}
	if b.X+b.W != line.X+line.W || title.X+title.W > b.X {
		t.Errorf("the badge %v does not stand beside the title %v at the line's end %d", b, title, line.X+line.W)
	}
	if title.W >= whole {
		t.Errorf("the title keeps its whole %dpx in %dpx, want it cut to an ellipsis", whole, title.W)
	}
}

const itemWrapSidebar = 460

// A control that would cost a description more than one row beside
// it, against the whole line, stands under the text at the line's end,
// at its natural width, rather than squeeze the description into a
// narrow column; with the room for both, and beside a description it
// costs one row at most, it stays beside the text at the line's end.
func TestAnItemWrapsAControlThatWouldSqueezeItsDescription(t *testing.T) {
	face := testFace(t)
	const controlW = 330
	lay := func(description string, width int) (*Item, *Spacer) {
		it := NewItem(face, "Width", description)
		control := NewSpacer(controlW, 36)
		it.SetControl(control, ItemControlNatural)
		layOutItems(it, width)
		return it, control
	}
	rows := func(it *Item) (around, whole int) {
		w := it.line.Bounds().W
		return it.desc.rowsAt(w, labelFlow{cut: controlW + itemLineGap, rows: 2}), it.desc.rowsAt(w, labelFlow{})
	}
	besideControl := func(it *Item, c render.Rect) bool {
		line := it.line.Bounds()
		return c.X+c.W == line.X+line.W && c.Y < it.desc.Bounds().Y+it.desc.Bounds().H
	}

	const oneLine = "Applies to every window that asks for it and to the ones that never do"
	const narrow = 560
	it, control := lay(oneLine, narrow)
	if b, w := rows(it); b <= w+1 {
		t.Fatalf("the description takes %d rows beside the control and %d on the line: the case under test needs it squeezed", b, w)
	}
	desc, c, line := it.desc.Bounds(), control.Bounds(), it.line.Bounds()
	if c.Y < desc.Y+desc.H || c.W != controlW || c.X+c.W != line.X+line.W {
		t.Errorf("the control %v does not stand under the description %v at the line's end %d", c, desc, line.X+line.W)
	}

	it, control = lay(oneLine, 1000)
	if !besideControl(it, control.Bounds()) {
		t.Errorf("with room for both the control %v does not stand beside the description %v at the line's end", control.Bounds(), it.desc.Bounds())
	}

	const oneRowMore = "Thickness of the separator line in pixels"
	it, control = lay(oneRowMore, narrow)
	if b, w := rows(it); b != w+1 {
		t.Fatalf("the short description takes %d rows beside the control and %d on the line: the case under test needs one more", b, w)
	}
	if !besideControl(it, control.Bounds()) {
		t.Errorf("beside a description it costs one row the control %v wrapped off the line's end", control.Bounds())
	}
}

// A part added below an item stands as far under its line as a wide
// control does, under the wide control when there is one, while a
// detail stays the text's gap under the description.
func TestAnItemsBelowPartSitsAsAWideControlDoes(t *testing.T) {
	face := testFace(t)
	wide := NewItem(face, "Wallpaper", "The picture behind the windows")
	wideControl := NewSpacer(200, 40)
	wide.SetControl(wideControl, ItemControlWide)
	below := NewItem(face, "Wallpaper", "The picture behind the windows")
	below.SetControl(NewSpacer(150, 20), ItemControlColumn)
	part := NewSpacer(200, 40)
	below.AddBelow(part)
	detail := NewSpacer(200, 40)
	below.AddDetail(detail)
	layOutItems(NewItemGroup(wide, below), 600)

	under := func(it *Item, w Widget) int {
		line := it.line.Bounds()
		return w.(Boundser).Bounds().Y - (line.Y + line.H)
	}
	if got, want := under(below, part), under(wide, wideControl); got != want || want != itemGap {
		t.Errorf("the part below stands %dpx under its line, a wide control %dpx, want both %d", got, want, itemGap)
	}
	if d, desc := detail.Bounds(), below.desc.Bounds(); d.Y-(desc.Y+desc.H) != itemTextGap {
		t.Errorf("the detail %v stands %dpx under the description %v, want %d", d, d.Y-(desc.Y+desc.H), desc, itemTextGap)
	}

	later := NewSpacer(200, 30)
	below.SetControl(later, ItemControlWide)
	layOutItems(below, 600)
	if under(below, later) != itemGap || part.Bounds().Y != later.Bounds().Y+later.Bounds().H+itemGap {
		t.Errorf("a wide control set after the part below stands at %v, the part at %v, want the control first", later.Bounds(), part.Bounds())
	}
}

// A row whose actions stand centred on a description wrapped beside
// them cut more of its rows than the squeeze check counted, which took
// the actions to stand at the top: Popup Layer's description ran four
// narrow rows beside its segments where it takes two on the whole line.
// At every width a control beside the text costs the description one
// row at most, as it is laid out.
func TestAControlBesideTheTextCostsItsDescriptionOneRowAtMost(t *testing.T) {
	face := testFace(t)
	const description = "Layer-shell layer popup notifications are placed on. Tearing mode demotes overlay to top."
	checked := 0
	for width := 360; width <= 760; width += 4 {
		it := NewItem(face, "Popup Layer", description)
		it.SetSmall(true)
		it.SetLines(1, 8)
		control := NewSpacer(250, 30)
		it.SetControl(control, ItemControlNatural)
		layOutItems(it, width)
		desc, c := it.desc.Bounds(), control.Bounds()
		if c.Y >= desc.Y+desc.H {
			continue
		}
		checked++
		lh := it.desc.lineBox(it.desc.style(it.desc))
		whole := it.desc.rowsAt(it.line.Bounds().W, labelFlow{})
		if rows := (desc.H + lh - 1) / lh; rows > whole+1 {
			t.Errorf("at %dpx the description takes %d rows beside the control and %d on the whole line", width, rows, whole)
		}
	}
	if checked == 0 {
		t.Fatal("at no width did the control stand beside the text")
	}
}

// openingRow is a type built over an Item that opens its own context
// menu, as an application's row does.
type openingRow struct {
	*Item
	opened int
}

func (r *openingRow) OpenContextMenu(Point) { r.opened++ }

// A clickable Item inside a type built over it hits as that type, so
// a right click on the row reaches the type's own menu; a plain Item
// still hits as itself.
func TestAnActivatableItemHitsAsTheTypeBuiltOverIt(t *testing.T) {
	face := goldenFace(t)
	row := &openingRow{Item: NewItem(face, "Network", "")}
	row.SetOnActivate(func() {})
	plain := NewItem(face, "Plain", "")
	plain.SetOnActivate(func() {})
	col := NewBox(Column, 0, 0)
	col.Append(row, false)
	col.Append(plain, false)
	arrangeTree(t, col, 400, 160)
	b := row.Bounds()
	at := Point{X: b.X + 20, Y: b.Y + b.H/2}
	if hit := col.HitTest(at); hit != Widget(row) {
		t.Errorf("a click on the row hits %T, want the row built over the item", hit)
	}
	r := &Router{Root: col}
	r.Move(at)
	r.Press(evdev.BTNRight, at, 0, NoInputTime)
	r.Release(evdev.BTNRight, at, NoInputTime)
	if row.opened != 1 {
		t.Errorf("a right click opened the row's menu %d times, want once", row.opened)
	}
	pb := plain.Bounds()
	if hit := col.HitTest(Point{X: pb.X + 20, Y: pb.Y + pb.H/2}); hit != Widget(plain) {
		t.Errorf("a click on a plain item hits %T, want the item", hit)
	}
}
