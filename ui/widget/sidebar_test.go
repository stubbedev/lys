package widget

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
)

// newTestSidebar builds a sidebar of a group with an active item, a
// badge and a submenu, over a content label, laid out width wide.
func newTestSidebar(t *testing.T, width int) (*Sidebar, *[]string) {
	t.Helper()
	face := goldenFace(t)
	var picked []string
	pick := func(s string) func() { return func() { picked = append(picked, s) } }
	s := NewSidebar(face, NewLabel(TextFace{Font: face, Px: 14}, "Content", 0))
	s.SetHeader(NewLabel(TextFace{Font: face, Px: 14}, "Acme Inc", 0))
	s.AddGroup("Platform",
		SidebarItem{Label: "Home", Icon: NewSymbol(SymbolMaximize, 16), Active: true, OnActivate: pick("home")},
		SidebarItem{Label: "Inbox", Icon: NewSymbol(SymbolSearch, 16), Badge: "24", OnActivate: pick("inbox")},
		SidebarItem{Label: "Settings", Icon: NewSymbol(SymbolCrosshair, 16), Items: []SidebarItem{
			{Label: "General", OnActivate: pick("general")},
			{Label: "Team", OnActivate: pick("team")},
		}},
	)
	s.SetFooter(NewLabel(TextFace{Font: face, Px: 14}, "lys", 0))
	arrangeStill(t, s, width, 400)
	arrangeStill(t, s, width, 400)
	return s, &picked
}

// Picking an item makes it the only active one; a parent toggles its
// submenu.
func TestSidebarItems(t *testing.T) {
	s, picked := newTestSidebar(t, 900)
	home, inbox, settings := s.rows[0], s.rows[1], s.rows[2]
	inbox.button.OnClick()
	if !inbox.button.HasState(StateChecked) || home.button.HasState(StateChecked) || len(*picked) != 1 {
		t.Fatalf("after picking Inbox: home %v inbox %v picked %v", home.button.HasState(StateChecked), inbox.button.HasState(StateChecked), *picked)
	}
	settings.button.OnClick()
	if !settings.sub.Visible() {
		t.Error("the submenu did not open")
	}
	s.rows[3].button.OnClick()
	if (*picked)[1] != "general" || !s.rows[3].button.HasState(StateChecked) {
		t.Errorf("submenu pick %v", *picked)
	}
}

// A wide sidebar collapses off canvas or to an icon rail and expands
// back; ToggleAction toggles it.
func TestSidebarCollapses(t *testing.T) {
	s, _ := newTestSidebar(t, 900)
	if s.dock.Bounds().W != sidebarWidth {
		t.Fatalf("expanded dock %d wide", s.dock.Bounds().W)
	}
	s.ToggleAction().Activate()
	arrangeStill(t, s, 900, 400)
	if s.Expanded() || s.dock.Visible() {
		t.Fatal("an off-canvas collapse left the dock showing")
	}
	s.Toggle()
	s.SetCollapse(SidebarIcon)
	s.Toggle()
	arrangeStill(t, s, 900, 400)
	if s.dock.Bounds().W != sidebarRail || s.rows[0].label.Visible() {
		t.Errorf("the icon rail is %d wide with labels %v", s.dock.Bounds().W, s.rows[0].label.Visible())
	}
	s.Toggle()
	arrangeStill(t, s, 900, 400)
	if !s.rows[0].label.Visible() || s.dock.Bounds().W != sidebarWidth {
		t.Error("expanding did not bring the labels and width back")
	}
}

// Below the narrow width the sidebar hides and Toggle opens it as a
// sheet, which a pick closes.
func TestSidebarNarrow(t *testing.T) {
	s, _ := newTestSidebar(t, 500)
	if !s.Narrow() || s.dock.Visible() {
		t.Fatal("a narrow sidebar still docks")
	}
	s.Toggle()
	if !s.sheet.Open() {
		t.Fatal("Toggle did not open the sheet")
	}
	s.rows[1].button.OnClick()
	if s.sheet.Open() {
		t.Error("a pick left the sheet open")
	}
	s.SetNarrowWidth(400)
	arrangeStill(t, s, 500, 400)
	if s.Narrow() || !s.dock.Visible() {
		t.Error("a lower narrow width did not dock the sidebar at 500px")
	}
}

// TestGoldenSidebar pins the expanded sidebar and the icon rail,
// in both palettes.
func TestGoldenSidebar(t *testing.T) {
	for _, tc := range []struct {
		name string
		th   *Theme
	}{{"dark", DarkTheme()}, {"light", LightTheme()}} {
		t.Run(tc.name, func(t *testing.T) {
			SetTheme(tc.th)
			defer SetTheme(nil)
			wide, _ := newTestSidebar(t, 800)
			rail, _ := newTestSidebar(t, 800)
			rail.SetCollapse(SidebarIcon)
			rail.SetExpanded(false)
			row := NewBox(Row, 16, 0).Append(wide, true).Append(rail, true)
			row.SetHomogeneous(true)
			NewGolden(t, row, "sidebar-"+tc.name, goldenTheme(tc.th), goldenFrame(1616, 320))
		})
	}
}

// A collapsible group folds its items on its label, SetActive picks an
// item from outside and shows it (opening its group and its submenu),
// and the width sets and drags within its bounds (#272).
func TestSidebarSettingsApp(t *testing.T) {
	s, _ := newTestSidebar(t, 900)
	s.AddCollapsibleGroup("Advanced", nil, false,
		SidebarItem{Label: "Developer", ID: "dev"},
		SidebarItem{Label: "Experimental", Items: []SidebarItem{{Label: "Flags", ID: "flags"}}},
	)
	arrangeStill(t, s, 900, 600)
	dev := s.rows[len(s.rows)-3]
	if dev.id != "dev" || IsVisible(dev.group) {
		t.Fatalf("collapsed group: row %q visible %v", dev.id, IsVisible(dev.group))
	}
	head := s.labels[len(s.labels)-1].(*Button)
	head.OnClick()
	if !IsVisible(dev.group) {
		t.Error("clicking the group label left it folded")
	}
	head.OnClick()

	if !s.SetActive("flags") {
		t.Fatal("SetActive did not find flags")
	}
	flags := s.rows[len(s.rows)-1]
	if !flags.button.HasState(StateChecked) || !IsVisible(flags.group) || !IsVisible(flags.parent) {
		t.Errorf("after SetActive: checked %v, group shown %v, submenu shown %v", flags.button.HasState(StateChecked), IsVisible(flags.group), IsVisible(flags.parent))
	}
	if s.rows[0].button.HasState(StateChecked) {
		t.Error("the previously active item stayed active")
	}
	if s.SetActive("nope") {
		t.Error("SetActive found an unknown id")
	}

	s.SetWidth(300)
	arrangeStill(t, s, 900, 600)
	if got := s.dock.Bounds().W; got != 300 {
		t.Fatalf("docked width %d after SetWidth(300)", got)
	}
	reported := 0
	s.OnWidthChanged = func(w int) { reported = w }
	s.SetResizable(200, 400)
	b := s.dock.Bounds()
	edge := Point{X: b.X + b.W, Y: b.Y + b.H/2}
	r := &Router{Root: s}
	r.Press(evdev.BTNLeft, edge, 0, NoInputTime)
	if r.Pressed() != Widget(s.edge) {
		t.Fatalf("a press on the panel's edge lands on %T, not the resize handle", r.Pressed())
	}
	past := Point{X: edge.X + 500, Y: edge.Y}
	r.Move(past)
	r.Release(evdev.BTNLeft, past, NoInputTime)
	if s.Width() != 400 || reported != 400 {
		t.Errorf("dragged past the bound: width %d reported %d, want 400", s.Width(), reported)
	}
}

// newGroupedSidebar is a sidebar of n collapsible groups of three items,
// each open when open, laid out width by height.
func newGroupedSidebar(t *testing.T, n int, open bool, width, height int) (*Sidebar, []*Button) {
	t.Helper()
	face := goldenFace(t)
	s := NewSidebar(face, NewLabel(TextFace{Font: face, Px: 14}, "Content", 0))
	s.SetCollapse(SidebarNone)
	heads := make([]*Button, 0, n)
	for range n {
		s.AddCollapsibleGroup("Bar Items: Workspaces & Windows", NewSymbol(SymbolSearch, 16), open,
			SidebarItem{Label: "One"}, SidebarItem{Label: "Two"}, SidebarItem{Label: "Three"})
		heads = append(heads, s.labels[len(s.labels)-1].(*Button))
	}
	arrangeStill(t, s, width, height)
	arrangeStill(t, s, width, height)
	return s, heads
}

// Groups that overflow the panel keep their headers, chevrons included,
// inside the viewport beside the scrollbar's gutter, not cut off under it.
func TestSidebarGroupsThatOverflowStayInsideTheViewport(t *testing.T) {
	s, heads := newGroupedSidebar(t, 12, true, 900, 400)
	sc := s.scroll
	if sc.nat.H <= sc.viewH {
		t.Fatalf("the groups (%d px) do not overflow the %d px viewport", sc.nat.H, sc.viewH)
	}
	right := sc.view.X + sc.viewW
	for i, h := range heads {
		if b := h.Bounds(); b.X+b.W > right {
			t.Errorf("header %d ends at x=%d, past the viewport's %d", i, b.X+b.W, right)
		}
	}
}

// The item made active shows wherever the groups are scrolled, the one of a
// folded group too, and one that shows already moves nothing.
func TestTheActiveItemIsScrolledIntoView(t *testing.T) {
	for _, open := range []bool{true, false} {
		s, _ := newGroupedSidebar(t, 12, open, 900, 400)
		s.AddCollapsibleGroup("Apps", NewSymbol(SymbolSearch, 16), open, SidebarItem{Label: "Agents"}, SidebarItem{Label: "Notes"})
		settle := func() {
			for range 2 {
				arrangeStill(t, s, 900, 400)
			}
		}
		settle()
		shows := func(id string) {
			t.Helper()
			if !s.SetActive(id) {
				t.Fatalf("no item is called %q", id)
			}
			settle()
			row := s.rows[slices.IndexFunc(s.rows, func(r *sidebarRow) bool { return r.id == id })]
			if b, view := row.button.Bounds(), s.scroll.view; b.Empty() || b.Y < view.Y || b.Y+b.H > view.Y+view.H {
				t.Errorf("open %t: %s at %+v is outside the view %+v", open, id, b, view)
			}
		}
		shows("Agents")
		_, at := s.scroll.Offset()
		if at == 0 {
			t.Fatalf("open %t: the item shows without scrolling", open)
		}
		s.SetActive("Agents")
		settle()
		if _, again := s.scroll.Offset(); again != at {
			t.Errorf("open %t: an item that shows moved the groups from %d to %d", open, at, again)
		}
		shows("One")
	}
}

// Groups shorter than the panel, every one folded, sit at its top rather
// than centred in it.
func TestSidebarFoldedGroupsSitAtTheTop(t *testing.T) {
	s, heads := newGroupedSidebar(t, 4, false, 900, 600)
	sc := s.scroll
	if sc.nat.H >= sc.viewH {
		t.Fatalf("the folded groups (%d px) fill the %d px viewport", sc.nat.H, sc.viewH)
	}
	if got, want := heads[0].Bounds().Y, sc.view.Y; got != want {
		t.Errorf("the first header is at y=%d, want the viewport's top %d", got, want)
	}
	heads[0].OnClick()
	arrangeStill(t, s, 900, 600)
	if got, want := heads[0].Bounds().Y, sc.view.Y; got != want {
		t.Errorf("after opening a group the first header is at y=%d, want %d", got, want)
	}
}

// A collapsible group's icon leads its header; without one the header
// is its label and chevron alone.
func TestSidebarGroupIconLeadsItsHeader(t *testing.T) {
	face := goldenFace(t)
	s := NewSidebar(face, NewLabel(TextFace{Font: face, Px: 14}, "Content", 0))
	hostStill(t, s)
	icon := NewSymbol(SymbolSearch, 16)
	s.AddCollapsibleGroup("With", icon, true, SidebarItem{Label: "One"})
	s.AddCollapsibleGroup("Without", nil, true, SidebarItem{Label: "Two"})
	with := s.labels[0].(*Button).child.(*Box).Children()
	if len(with) != 3 || with[0] != Widget(icon) {
		t.Errorf("the header with an icon holds %d parts, first %T; want the icon, the label and the chevron", len(with), with[0])
	}
	if without := s.labels[1].(*Button).child.(*Box).Children(); len(without) != 2 {
		t.Errorf("the header without an icon holds %d parts, want the label and the chevron", len(without))
	}
}

// An item's row is highlighted while the pointer is over it or the
// keyboard focus is on it: OnHighlight hears it once on and once off,
// however the two overlap, and never for another row.
func TestSidebarItemHighlightFollowsThePointerAndTheFocus(t *testing.T) {
	face := goldenFace(t)
	var heard []string
	tell := func(id string) func(bool) {
		return func(on bool) { heard = append(heard, fmt.Sprintf("%s %v", id, on)) }
	}
	s := NewSidebar(face, NewLabel(TextFace{Font: face, Px: 14}, "Content", 0))
	s.AddGroup("Platform",
		SidebarItem{Label: "Home", OnActivate: func() {}, OnHighlight: tell("home")},
		SidebarItem{Label: "Inbox", OnActivate: func() {}, OnHighlight: tell("inbox")},
		SidebarItem{Label: "Plain", OnActivate: func() {}},
	)
	arrangeStill(t, s, 900, 400)
	home, inbox, plain := s.rows[0].button, s.rows[1].button, s.rows[2].button
	r := &Router{Root: s}
	at := func(b *Button) Point { c := b.Bounds(); return Point{X: c.X + c.W/2, Y: c.Y + c.H/2} }
	r.Move(at(home))
	r.Move(at(home))
	if err := r.SetFocus(home); err != nil {
		t.Fatal(err)
	}
	r.Move(at(inbox))
	if err := r.SetFocus(plain); err != nil {
		t.Fatal(err)
	}
	r.Move(at(plain))
	r.Leave()
	want := []string{"home true", "inbox true", "home false", "inbox false"}
	if !slices.Equal(heard, want) {
		t.Errorf("the rows heard %q, want %q", heard, want)
	}
}

// laidDivider is a laid-out widget that resizes by a divider, the
// divider's line in it, and what of it the pointer and the keys land on.
type laidDivider struct {
	root Widget
	grip Widget
	line func() render.Rect
	// at is where the divider stands, and extent what it divides.
	at     func() int
	extent int
}

// The room the dividers are laid out in, where they stand, and the bounds
// they move in.
const (
	dividerRoomW, dividerRoomH = 900, 400
	dividerStart               = 300
	dividerLeast, dividerMost  = 200, 600
)

// The widgets a divider resizes, each laid out afresh, telling moved of a
// move the user finished.
var laidDividers = []struct {
	name string
	lay  func(t *testing.T, moved func()) laidDivider
}{
	{"paned", func(t *testing.T, moved func()) laidDivider {
		p := NewPaned(Row, NewSpacer(dividerLeast, 0), NewSpacer(0, 0))
		p.SetMaxPosition(dividerMost)
		p.SetPosition(dividerStart)
		p.OnMoved = moved
		arrangeStill(t, p, dividerRoomW, dividerRoomH)
		return laidDivider{root: p, grip: p, line: p.sepRect, at: p.Position, extent: dividerRoomW - panedHandleW}
	}},
	{"sidebar", func(t *testing.T, moved func()) laidDivider {
		s, _ := newTestSidebar(t, dividerRoomW)
		s.SetWidth(dividerStart)
		s.SetResizable(dividerLeast, dividerMost)
		s.OnWidthChanged = func(int) { moved() }
		arrangeStill(t, s, dividerRoomW, dividerRoomH)
		return laidDivider{root: s, grip: s.edge, line: s.edgeLine, at: s.Width, extent: dividerRoomW}
	}},
}

// The edge of a Sidebar moves by the keys that move a Paned's divider, as
// far and within the same bounds, and tells of a move once and of a key
// that moved nothing never.
func TestEveryDividerMovesByTheSameKeys(t *testing.T) {
	for _, tc := range []struct {
		name     string
		keys     []KeyAction
		disabled bool
		// want is where it stands after the keys, steps of a key from there.
		want, steps int
		moves       int
	}{
		{name: "Right", keys: []KeyAction{KeyRight}, want: dividerStart, steps: 1, moves: 1},
		{name: "Left", keys: []KeyAction{KeyLeft}, want: dividerStart, steps: -1, moves: 1},
		{name: "Home", keys: []KeyAction{KeyHome}, want: dividerLeast, moves: 1},
		{name: "End", keys: []KeyAction{KeyEnd}, want: dividerMost, moves: 1},
		{name: "Left at the least", keys: []KeyAction{KeyHome, KeyLeft}, want: dividerLeast, moves: 1},
		{name: "Right at the most", keys: []KeyAction{KeyEnd, KeyRight}, want: dividerMost, moves: 1},
		{name: "keys across it", keys: []KeyAction{KeyUp, KeyDown, KeyEnter}, want: dividerStart},
		{name: "disabled", keys: []KeyAction{KeyRight, KeyEnd}, disabled: true, want: dividerStart},
	} {
		for _, d := range laidDividers {
			t.Run(tc.name+"/"+d.name, func(t *testing.T) {
				moves := 0
				laid := d.lay(t, func() { moves++ })
				r := &Router{Root: laid.root}
				if err := r.SetFocus(laid.grip); err != nil {
					t.Fatal(err)
				}
				if tc.disabled {
					laid.root.(interface{ SetEnabled(bool) }).SetEnabled(false)
				}
				for _, k := range tc.keys {
					r.KeyAction(k, 0)
				}
				arrangeStill(t, laid.root, dividerRoomW, dividerRoomH)
				if got, want := laid.at(), tc.want+tc.steps*laid.extent/dividerKeySteps; got != want {
					t.Errorf("the divider stands at %d, want %d", got, want)
				}
				if moves != tc.moves {
					t.Errorf("it told of %d moves, want %d", moves, tc.moves)
				}
			})
		}
	}
}

// Assistive technology reads every divider as a splitter it can focus, and
// Tab lands on it.
func TestEveryDividerReadsAsASplitter(t *testing.T) {
	for _, d := range laidDividers {
		t.Run(d.name, func(t *testing.T) {
			laid := d.lay(t, func() {})
			if st := Describe(laid.grip); st.Role != RoleSplitter || !st.Focusable || !st.TabStop {
				t.Errorf("the divider reads as %s, focusable %v, a Tab stop %v; want a splitter that is both", st.Role, st.Focusable, st.TabStop)
			}
		})
	}
}

// The press that drags a divider reports it once, as the drag ends, and one
// that moves nothing never.
func TestEveryDividerTellsOfADragOnce(t *testing.T) {
	for _, tc := range []struct {
		name  string
		by    []int
		moves int
	}{
		{name: "a drag", by: []int{20, 40}, moves: 1},
		{name: "a click"},
	} {
		for _, d := range laidDividers {
			t.Run(tc.name+"/"+d.name, func(t *testing.T) {
				moves := 0
				laid := d.lay(t, func() { moves++ })
				line := laid.line()
				at := Point{X: line.X, Y: line.Y + line.H/2}
				r := &Router{Root: laid.root}
				r.Press(evdev.BTNLeft, at, 0, NoInputTime)
				want := dividerStart
				for _, by := range tc.by {
					want = dividerStart + by
					r.Move(Point{X: at.X + by, Y: at.Y})
				}
				if moves != 0 {
					t.Error("it told of the move while the drag went on")
				}
				r.Release(evdev.BTNLeft, at, NoInputTime)
				if moves != tc.moves || laid.at() != want {
					t.Errorf("it told of %d moves and stands at %d, want %d and %d", moves, laid.at(), tc.moves, want)
				}
			})
		}
	}
}

// Tab reaches the edge of a sidebar after the panel's rows and before the
// content, and only while the panel resizes; the edge has a name of its own
// until the app gives it one.
func TestTheEdgeOfASidebarIsAStopBetweenThePanelAndTheContent(t *testing.T) {
	face := goldenFace(t)
	content := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "Content", 0), 0, 0)
	s := NewSidebar(face, content)
	s.AddGroup("", SidebarItem{Label: "Home", OnActivate: func() {}})
	s.SetResizable(dividerLeast, dividerMost)
	arrangeStill(t, s, dividerRoomW, dividerRoomH)
	row := s.rows[0].button
	r := &Router{Root: s}
	walk := func() (stops []Widget) {
		if err := r.SetFocus(row); err != nil {
			t.Fatal(err)
		}
		for r.FocusNext(); r.Focused() != Widget(row); r.FocusNext() {
			stops = append(stops, r.Focused())
		}
		return stops
	}
	if got := walk(); !slices.Equal(got, []Widget{s.edge, content}) {
		t.Errorf("Tab from the row reaches %T, want the edge and then the content", got)
	}
	if got := Describe(s.edge).Name; got == "" {
		t.Error("the edge has no name")
	}
	s.SetEdgeName("Named")
	if got := Describe(s.edge).Name; got != "Named" {
		t.Errorf("the edge is named %q, want the name it was given", got)
	}
	s.SetResizable(0, 0)
	if got := walk(); !slices.Equal(got, []Widget{content}) {
		t.Errorf("Tab from the row of a sidebar that does not resize reaches %T, want the content alone", got)
	}
}

// The user resizes a sidebar no wider than leaves the content its minimum,
// however wide its bounds let it be.
func TestASidebarLeavesTheContentItsMinimum(t *testing.T) {
	const content = 500
	s := NewSidebar(goldenFace(t), NewSpacer(content, 0))
	s.SetResizable(dividerLeast, dividerMost)
	arrangeStill(t, s, dividerRoomW, dividerRoomH)
	s.edge.KeyAction(KeyEnd, 0)
	if got, want := s.Width(), dividerRoomW-content; got != want {
		t.Errorf("End resizes the sidebar to %d, want %d", got, want)
	}
}

// A Sidebar's resizing edge is the divider a Paned has: the line as
// wide, in the theme's shade at rest, under the pointer, while pressed
// and when disabled, grabbed as far beside it and no farther, under
// the same cursor.
func TestEveryDividerLooksAndGrabsAlike(t *testing.T) {
	// An opaque border reads back as itself over the panel a sidebar's
	// line lies on, as it does over the nothing between two panes.
	th := DarkTheme()
	th.Border = render.RGB(0x30, 0x40, 0x50)
	SetTheme(th)
	t.Cleanup(func() { SetTheme(nil) })
	before := func(line render.Rect) int { return line.X - atScale(panedHandleSlop) }
	past := func(line render.Rect) int { return line.X + line.W + atScale(panedHandleSlop) }
	rest := func(th *Theme) Color { return th.Border }
	hovered := func(th *Theme) Color { return th.TextMuted }
	for _, tc := range []struct {
		name     string
		pointer  func(line render.Rect) int
		press    bool
		disabled bool
		grabs    bool
		shade    func(th *Theme) Color
	}{
		{name: "on the line", pointer: func(line render.Rect) int { return line.X }, grabs: true, shade: hovered},
		{name: "pressing the line", pointer: func(line render.Rect) int { return line.X }, press: true, grabs: true, shade: func(th *Theme) Color { return th.Accent }},
		{name: "where the slop starts", pointer: before, grabs: true, shade: hovered},
		{name: "before the slop", pointer: func(line render.Rect) int { return before(line) - 1 }, shade: rest},
		{name: "where the slop ends", pointer: func(line render.Rect) int { return past(line) - 1 }, grabs: true, shade: hovered},
		{name: "past the slop", pointer: past, shade: rest},
		{name: "disabled", pointer: func(line render.Rect) int { return line.X }, disabled: true, shade: func(th *Theme) Color { return th.DisabledText() }},
	} {
		for _, d := range laidDividers {
			t.Run(tc.name+"/"+d.name, func(t *testing.T) {
				laid := d.lay(t, func() {})
				line := laid.line()
				if got, want := line.W, atScale(panedHandleW); got != want {
					t.Fatalf("the line %+v is %d wide, want %d", line, got, want)
				}
				if tc.disabled {
					laid.root.(interface{ SetEnabled(bool) }).SetEnabled(false)
				}
				at := Point{X: tc.pointer(line), Y: line.Y + line.H/2}
				r := &Router{Root: laid.root}
				r.Move(at)
				if tc.press {
					r.Press(evdev.BTNLeft, at, 0, NoInputTime)
				}
				if grabs := r.Hovered() == laid.grip; grabs != tc.grabs {
					t.Errorf("the pointer at %v hovers %T: grabbing the divider is %v, want %v", at, r.Hovered(), grabs, tc.grabs)
				}
				if tc.grabs {
					if got := HoverCursor(r.Hovered()); got != xcursor.ShapeColResize {
						t.Errorf("the cursor on the divider is %q, want %q", got, xcursor.ShapeColResize)
					}
				}
				data := paintTree(laid.root, dividerRoomW, dividerRoomH)
				got := render.ColorFromBytes(data[at.Y*render.Stride(dividerRoomW)+line.X*4:])
				if want := tc.shade(Current()); got != want {
					t.Errorf("the line paints %#08x, want %#08x", uint32(got), uint32(want))
				}
			})
		}
	}
}

// A sidebar that does not resize has no divider: its edge grabs
// nothing, and paints the same with the pointer on it as without.
func TestASidebarThatDoesNotResizeHasNoDivider(t *testing.T) {
	s, _ := newTestSidebar(t, dividerRoomW)
	line := s.edgeLine()
	at := Point{X: line.X, Y: line.Y + line.H/2}
	edge := func() Color {
		data := paintTree(s, dividerRoomW, dividerRoomH)
		return render.ColorFromBytes(data[at.Y*render.Stride(dividerRoomW)+at.X*4:])
	}
	away := edge()
	r := &Router{Root: s}
	r.Move(at)
	if r.Hovered() == Widget(s.edge) {
		t.Error("the edge of a sidebar that does not resize grabs the pointer")
	}
	r.Press(evdev.BTNLeft, at, 0, NoInputTime)
	if got := edge(); got != away {
		t.Errorf("the edge paints %#08x under a press, want what it paints without, %#08x", uint32(got), uint32(away))
	}
}

// A sidebar that resizes paints its divider and nothing else of its own, so
// a window that grows repaints none of the panel, and a hover the line alone.
func TestASidebarsDividerCostsItsLineAlone(t *testing.T) {
	s, _ := newTestSidebar(t, dividerRoomW)
	s.SetResizable(sidebarRail, dividerRoomW)
	root := NewBox(Row, 0, 0)
	root.Append(s, true)
	relaidOut(root, dividerRoomW, dividerRoomH)
	paintTree(root, dividerRoomW, dividerRoomH)
	CollectDamage(root)
	line := s.edgeLine()
	if _, damage := relaidOut(root, dividerRoomW+20, dividerRoomH); damage.Empty() || damage.X < line.X+line.W {
		t.Errorf("a wider window repaints %+v, want nothing up to the divider %+v", damage, line)
	}
	(&Router{Root: root}).Move(Point{X: line.X, Y: line.Y + line.H/2})
	if _, damage := relaidOut(root, dividerRoomW+20, dividerRoomH); damage != line {
		t.Errorf("the pointer on the divider repaints %+v, want its line %+v", damage, line)
	}
}
