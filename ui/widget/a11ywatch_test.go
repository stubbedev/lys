package widget

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

type readNode struct {
	w    Widget
	st   A11yState
	kids []Widget
}

// readTree is what an assistive technology reads of root's tree.
func readTree(root Widget) []readNode {
	n := readNode{w: root, st: Describe(root), kids: AppendAccessibleChildren(root, nil)}
	out := []readNode{n}
	for _, k := range n.kids {
		out = append(out, readTree(k)...)
	}
	return out
}

func sameReading(a, b []readNode) bool {
	return slices.EqualFunc(a, b, func(x, y readNode) bool {
		return x.w == y.w && x.st == y.st && slices.Equal(x.kids, y.kids)
	})
}

// a11yStage is one of everything whose reading changes, laid out.
type a11yStage struct {
	clock    *animClock
	root     *Box
	router   *Router
	label    *Label
	button   *Button
	entry    *Entry
	check    *CheckButton
	toggle   *ToggleButton
	slider   *Slider
	progress *ProgressBar
	revealer *Revealer
	scroll   *Scroll
	menu     *Menu
	list     *Command
}

func newA11yStage(t *testing.T) *a11yStage {
	face := TextFace{Font: entryFace(t), Px: 14}
	label := func(text string) *Label { return NewLabel(face, text, 0) }
	t.Helper()
	s := &a11yStage{clock: pinAnimClock(t)}
	s.label = label("before")
	s.button = NewButton(label("Delete"), 4, 4)
	s.entry = NewEntry(face, 0)
	s.entry.SetText("hello")
	s.check = NewCheckButton(false)
	s.toggle = NewToggleButton(label("Bold"), 4, 4)
	s.slider = NewSlider(0, 100, 5, 40)
	s.progress = NewProgressBar(0.25)
	s.revealer = NewRevealer(label("details"))
	rows := NewBox(Column, 0, 0)
	for range 40 {
		rows.Append(NewBox(Row, 4, 0).Append(label("row"), false), false)
	}
	s.scroll = NewScroll(rows)
	s.scroll.SetSizeRequest(100, 60)
	nothing := func() {}
	s.menu = NewMenu(face, MenuItem{Label: "Open", OnClick: nothing}, MenuItem{Label: "Wrap", Kind: ItemCheck, OnClick: nothing},
		MenuItem{Label: "Recent", Items: []MenuItem{{Label: "a.txt", OnClick: nothing}}})
	s.list = NewCommandList(face, CommandGroup{Items: []CommandItem{{Label: "One", Check: CommandUnchecked}, {Label: "Two"}}})
	s.root = NewBox(Column, 0, 0)
	for _, w := range []Widget{s.menu, s.list, s.label, s.button, s.entry, s.check, s.toggle, s.slider, s.progress, s.revealer, s.scroll} {
		s.root.Append(w, false)
	}
	s.router = &Router{Root: s.root}
	s.clock.host(t, s.root)
	s.frame()
	return s
}

func (s *a11yStage) frame() {
	SizeWithin(s.root, Size{W: 300, H: 600})
	s.root.Arrange(render.Rect{W: 300, H: 600})
	CollectDamage(s.root)
}

func (s *a11yStage) read() (tree []readNode, focus Widget) {
	return readTree(s.root), AccessibleFocusOf(s.router.Focused())
}

// Whatever an assistive technology reads differently after a step was
// marked in that step, the frame that lays a change out counting as one
// of its own: the bridge has no other way to know.
func TestWhateverIsReadDifferentlyIsMarked(t *testing.T) {
	focused := func(s *a11yStage) {
		if err := s.router.SetFocus(s.button); err != nil {
			panic(err)
		}
	}
	for _, c := range []struct {
		name   string
		before func(s *a11yStage)
		change func(s *a11yStage)
	}{
		{name: "focus gained", change: focused},
		{name: "focus cleared", before: focused, change: func(s *a11yStage) { _ = s.router.SetFocus(nil) }},
		{name: "focus stepped", before: focused, change: func(s *a11yStage) { s.router.FocusNext() }},
		{name: "focused widget removed", before: focused, change: func(s *a11yStage) {
			s.root.Remove(s.button)
			s.router.Forget(s.button)
		}},
		{name: "text", change: func(s *a11yStage) { s.label.SetText("after") }},
		{name: "text of the same width", change: func(s *a11yStage) { s.label.SetText("ebfore") }},
		{name: "typed", before: func(s *a11yStage) { _ = s.router.SetFocus(s.entry) }, change: func(s *a11yStage) { s.router.Type('x') }},
		{name: "caret", change: func(s *a11yStage) { s.entry.SetCaret(1) }},
		{name: "selection", change: func(s *a11yStage) { s.entry.Select(1, 3) }},
		{name: "checked", change: func(s *a11yStage) { s.check.SetChecked(true) }},
		{name: "pressed", change: func(s *a11yStage) { s.toggle.SetActive(true) }},
		{name: "slider value", change: func(s *a11yStage) { s.slider.SetValue(60) }},
		{name: "menu row highlighted", before: func(s *a11yStage) { _ = s.router.SetFocus(s.menu) }, change: func(s *a11yStage) { s.router.KeyAction(KeyDown, 0) }},
		{name: "menu row checked", change: func(s *a11yStage) { s.menu.activate(1) }},
		{name: "menu rows replaced", change: func(s *a11yStage) { s.menu.SetItems(MenuItem{Label: "Close"}) }},
		{name: "submenu opened", change: func(s *a11yStage) { s.menu.SubmenuOpened(2) }},
		{name: "submenu closed", before: func(s *a11yStage) { s.menu.SubmenuOpened(2) }, change: func(s *a11yStage) { s.menu.SubmenuClosed() }},
		{name: "option highlighted", change: func(s *a11yStage) { s.list.KeyAction(KeyDown, 0) }},
		{name: "option chosen", change: func(s *a11yStage) { s.list.rows[0].setCheck(CommandChecked) }},
		{name: "progress value", change: func(s *a11yStage) { s.progress.SetValue(0.75) }},
		{name: "expansion", change: func(s *a11yStage) { s.button.SetAccessibleExpansion(ExpansionExpanded) }},
		{name: "name", change: func(s *a11yStage) { s.button.SetAccessibleName("Remove") }},
		{name: "tooltip", change: func(s *a11yStage) { s.button.SetTooltip("Remove it") }},
		{name: "container disabled", change: func(s *a11yStage) { s.root.SetEnabled(false) }},
		{name: "hidden", change: func(s *a11yStage) { s.button.SetVisible(false) }},
		{name: "child added", change: func(s *a11yStage) { s.root.Append(NewSwitch(true), false) }},
		{name: "child removed", change: func(s *a11yStage) { s.root.Remove(s.label) }},
		{name: "scrolled", change: func(s *a11yStage) { s.scroll.SetOffset(0, 30) }},
		{name: "scrolled far", change: func(s *a11yStage) { s.scroll.SetOffset(0, 400) }},
		{name: "revealed", change: func(s *a11yStage) { s.revealer.SetRevealed(true) }},
		{name: "revealed by a fade", before: func(s *a11yStage) { s.revealer.SetTransition(RevealFade) }, change: func(s *a11yStage) { s.revealer.SetRevealed(true) }},
		{name: "concealed", before: func(s *a11yStage) {
			s.revealer.SetRevealed(true)
			s.revealer.Finish()
		}, change: func(s *a11yStage) { s.revealer.SetRevealed(false) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newA11yStage(t)
			if c.before != nil {
				c.before(s)
				s.frame()
			}
			marked := a11yMarks(t)
			tree, focus := s.read()
			moved := false
			step := func(what string) {
				t.Helper()
				now, at := s.read()
				differs := !sameReading(tree, now) || focus != at
				if said := marked(); differs && !said {
					t.Errorf("%s: the tree reads differently and nothing marked it", what)
				}
				moved = moved || differs
				tree, focus = now, at
				marked()
			}
			c.change(s)
			step("the change")
			s.frame()
			step("its frame")
			for range 60 {
				s.clock.step()
				step("an animation's step")
				s.frame()
				step("an animation's frame")
			}
			if !moved {
				t.Error("the change reads as nothing: the case tests nothing")
			}
		})
	}
}

// What reads as it did is marked by nothing, so an idle application
// stays asleep: setting what is already set, a frame that lays out the
// same, and reading the tree itself, scrolled rows and all.
func TestWhatReadsTheSameIsNotMarked(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(s *a11yStage)
	}{
		{"a frame", func(s *a11yStage) { s.frame() }},
		{"the same focus", func(s *a11yStage) { _ = s.router.SetFocus(s.button) }},
		{"the same text", func(s *a11yStage) { s.label.SetText("before") }},
		{"the same value", func(s *a11yStage) { s.slider.SetValue(40) }},
		{"the same reveal", func(s *a11yStage) { s.revealer.SetRevealed(true) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newA11yStage(t)
			_ = s.router.SetFocus(s.button)
			s.slider.SetValue(40)
			s.revealer.SetRevealed(true)
			s.scroll.SetOffset(0, 400)
			for range 60 {
				s.clock.step()
				s.frame()
			}
			marked := a11yMarks(t)
			s.read()
			if marked() {
				t.Error("reading the tree marked it changed")
			}
			c.do(s)
			if marked() {
				t.Error("marked a change nothing reads")
			}
		})
	}
}

// keyedNodeless takes the keys and holds no node, so its focus restyles
// nothing.
type keyedNodeless struct{ Nodeless }

func (*keyedNodeless) Measure(Axis, int) Sizes   { return FixedSizes(10) }
func (*keyedNodeless) Arrange(render.Rect)       {}
func (*keyedNodeless) Paint(*render.Canvas)      {}
func (*keyedNodeless) HitTest(Point) Widget      { return nil }
func (*keyedNodeless) KeyAction(KeyAction, Mods) {}

func TestFocusOnAWidgetWithNoStyleIsMarked(t *testing.T) {
	keyed := &keyedNodeless{}
	router := &Router{Root: keyed}
	marked := a11yMarks(t)
	for _, c := range []struct {
		name  string
		to    Widget
		moves bool
	}{
		{"set", keyed, true},
		{"set again", keyed, false},
		{"cleared", nil, true},
	} {
		if err := router.SetFocus(c.to); err != nil {
			t.Fatal(err)
		}
		if got := marked(); got != c.moves {
			t.Errorf("focus %s: marked %v, want %v", c.name, got, c.moves)
		}
	}
}

// A revealer at its surface's root fades through the surface, owing no
// frame as its child leaves the tree.
func TestAChildFadedOutThroughTheSurfaceIsMarked(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := revealerAt(t, c, RevealFade)
	surfaceFadeFor(t, r)
	r.SetRevealed(true)
	r.Finish()
	paintReveal(r)
	CollectDamage(r)
	r.SetRevealed(false)
	marked := a11yMarks(t)
	for range 1000 {
		had := len(r.Children())
		marked()
		more := c.step()
		if len(r.Children()) != had {
			if !marked() {
				t.Error("the child left the tree and nothing marked it")
			}
			return
		}
		if !more {
			break
		}
	}
	t.Error("the child never left the tree")
}

func TestReadingTheShowcaseMarksNothing(t *testing.T) {
	show := buildShowcase(t)
	cv := render.New(make([]byte, render.Stride(showW)*showH), render.Stride(showW), showW, showH)
	paintFrame(cv, show.root, showW, showH, Current().Bg, render.Rect{W: showW, H: showH})
	readTree(show.root)
	marked := a11yMarks(t)
	readTree(show.root)
	if marked() {
		t.Error("reading the showcase marked it changed: a bridge would read it again for good")
	}
}

func TestAWatchHoldsOneMarkUntilItIsReceived(t *testing.T) {
	first, second := a11yMarks(t), a11yMarks(t)
	for range 3 {
		MarkA11yChanged()
	}
	if !first() || first() {
		t.Error("three marks are not one value to receive")
	}
	if !second() {
		t.Error("one watch received the other's mark")
	}
}

func TestAStoppedWatchHearsNothingAndCostsNothing(t *testing.T) {
	changed, stop := WatchA11y()
	stop()
	stop()
	MarkA11yChanged()
	select {
	case <-changed:
		t.Error("a stopped watch heard a mark")
	case <-time.After(0):
	}
	if a11yWatches.Load() != nil {
		t.Error("a mark still walks the watches with none left")
	}
	testbuild.SkipAllocBudget(t)
	if allocs := testbuild.AllocsPerRun(100, MarkA11yChanged); allocs != 0 {
		t.Errorf("a mark nobody watches allocates %v times", allocs)
	}
	_, stop = WatchA11y()
	defer stop()
	if allocs := testbuild.AllocsPerRun(100, MarkA11yChanged); allocs != 0 {
		t.Errorf("a watched mark allocates %v times", allocs)
	}
}
