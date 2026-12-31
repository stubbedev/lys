package app

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/atspi"
	"github.com/stubbedev/lys/ui/internal/atspi/proto"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// popoverStage is an application with one window holding a focused
// button, whose popovers open on fake surfaces under the real loop and
// close bookkeeping.
type popoverStage struct {
	a      *Application
	win    *hostWindow
	button *widget.Button
}

func newPopoverStage(t *testing.T) *popoverStage {
	t.Helper()
	s := &popoverStage{button: widget.NewButton(widget.NewLabel(widget.TextFace{Font: testFace(t), Px: 14}, "File", 0), 4, 4)}
	root := widget.NewBox(widget.Column, 0, 0).Append(s.button, false)
	widget.SizeWithin(root, widget.Size{W: 400, H: 300})
	root.Arrange(render.Rect{W: 400, H: 300})
	s.a = &Application{anim: anim.NewClock(time.Now), sess: wlsession.Unconnected(), wake: func(time.Duration) {}}
	s.win = &hostWindow{host: &fakeHost{w: 400, h: 300}, router: &widget.Router{Root: root}, anim: s.a.anim}
	s.a.windows = []*hostWindow{s.win}
	if err := s.win.router.SetFocus(s.button); err != nil {
		t.Fatal(err)
	}
	return s
}

// open is a menuOpener.
func (s *popoverStage) open(cfg PopoverConfig) (*Popover, error) {
	op, surf, _, _ := newLoopPopover(cfg.Content)
	surf.x, surf.y = 30, 40
	op.host = s.win.host
	p := op.popover
	p.parent, p.host = cfg.Parent, s.win.host
	done := func() {
		surf.dismissed, surf.destroyed = true, true
		if p.settle() {
			cfg.OnClosed()
		}
	}
	op.fireClosed, p.closeFn, p.teardown = done, done, done
	p.focus = op.router.SetFocus
	if cfg.Parent != nil {
		cfg.Parent.children = append(cfg.Parent.children, p)
	}
	widget.SizeWithin(op.keyRoot, widget.Size{W: 200, H: 400})
	op.keyRoot.Arrange(render.Rect{W: 200, H: 400})
	s.a.openPopovers = append(s.a.openPopovers, op)
	return p, nil
}

func (s *popoverStage) openMenu(t *testing.T, items ...widget.MenuItem) *MenuPopover {
	t.Helper()
	m, err := accelApp().openMenuPopover(MenuPopoverConfig{Anchor: s.button, Face: testFace(t), SizePx: 13, Items: items}, s.open)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func (s *popoverStage) pass(t *testing.T) {
	t.Helper()
	if err := s.a.drivePopovers(time.Now()); err != nil {
		t.Fatal(err)
	}
}

// key presses a key as the loop hands it to the popover that holds the
// keyboard.
func (s *popoverStage) key(a widget.KeyAction) { s.a.keyPopover().keyRoot.KeyAction(a, 0) }

// atReader reads the application as an assistive technology does.
type atReader struct {
	t    *testing.T
	conn *dbus.Conn
	name string
}

type atRef struct {
	Name string
	Path dbus.ObjectPath
}

// atItem is one object of the application, by the Cache's entry.
type atItem struct {
	Path, App, Parent atRef
	Index, Children   int32
	Interfaces        []string
	Name              string
	Role              uint32
	Description       string
	States            []uint32
}

const (
	atRoleCheckMenuItem = 8
	atRoleComboBox      = 11
	atRoleListItem      = 32
	atRoleMenu          = 33
	atRoleMenuItem      = 35
	atRolePushButton    = 43
	atStateChecked      = 4
	atStateExpandable   = 9
	atStateExpanded     = 10
	atStateFocused      = 12
)

func (i atItem) has(state int) bool { return i.States[0]&(1<<state) != 0 }

func (r *atReader) items() []atItem {
	r.t.Helper()
	var out []atItem
	if err := r.conn.Object(r.name, atspi.CachePath).Call("org.a11y.atspi.Cache.GetItems", 0).Store(&out); err != nil {
		r.t.Fatal(err)
	}
	return out
}

func named(items []atItem, name string) (atItem, bool) {
	i := slices.IndexFunc(items, func(it atItem) bool { return it.Name == name })
	if i < 0 {
		return atItem{}, false
	}
	return items[i], true
}

func focusedName(items []atItem) string {
	for _, it := range items {
		if it.has(atStateFocused) {
			return it.Name
		}
	}
	return ""
}

func (s *popoverStage) read(t *testing.T) *atReader {
	t.Helper()
	bus := dbustest.Start(t)
	name := fmt.Sprintf("org.a11y.atspi.lysui.popover.p%d", os.Getpid())
	t.Cleanup(s.a.stopAccessibility)
	if err := serveResult(t, s.a, A11YOptions{Address: bus.Address, Name: name, Interval: time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	return &atReader{t: t, conn: bus.Conn(t), name: name}
}

// A menu opened in a served application is read through the bridge: its
// entries under the menu, the menu under the window, a submenu under the
// menu it opened from, the focus on the highlighted entry; and it is
// gone, the focus back in the window, once it closed.
func TestAnOpenMenuIsReadThroughTheBridge(t *testing.T) {
	s := newPopoverStage(t)
	at := s.read(t)
	pumpUntil(t, s.a, func() bool { return focusedName(at.items()) == "File" })

	ran := make(chan string, 1)
	m := s.openMenu(t,
		widget.MenuItem{Label: "Open", OnClick: func() { ran <- "open" }},
		widget.MenuItem{Label: "Wrap", Kind: widget.ItemCheck, Checked: true, OnClick: func() {}},
		widget.MenuItem{Label: "Recent", Items: []widget.MenuItem{{Label: "a.txt", OnClick: func() {}}}},
	)
	s.pass(t)
	s.key(widget.KeyDown)
	pumpUntil(t, s.a, func() bool { return focusedName(at.items()) == "Open" })

	items := at.items()
	parentOf := func(it atItem) atItem {
		t.Helper()
		i := slices.IndexFunc(items, func(o atItem) bool { return o.Path == it.Parent })
		if i < 0 {
			t.Fatalf("%q has a parent %v nobody serves", it.Name, it.Parent)
		}
		return items[i]
	}
	for i, c := range []struct {
		name string
		role uint32
	}{{"Open", atRoleMenuItem}, {"Wrap", atRoleCheckMenuItem}, {"Recent", atRoleMenuItem}} {
		it, ok := named(items, c.name)
		if !ok || it.Role != c.role || int(it.Index) != i || parentOf(it).Role != atRoleMenu {
			t.Errorf("%s reads as %+v (served %t), want role %d at %d of the menu", c.name, it, ok, c.role, i)
		}
	}
	if it, _ := named(items, "Wrap"); !it.has(atStateChecked) {
		t.Error("the checked entry does not read as checked")
	}
	open, _ := named(items, "Open")
	menu := parentOf(open)
	button, _ := named(items, "File")
	window := parentOf(menu)
	if button.Role != atRolePushButton || window.Role != atRoleFrame || parentOf(parentOf(button)).Path != window.Path {
		t.Errorf("the menu is under %+v, want the window the button is in", window)
	}

	s.key(widget.KeyEnd)
	s.key(widget.KeyRight)
	s.pass(t)
	s.key(widget.KeyDown)
	pumpUntil(t, s.a, func() bool { return focusedName(at.items()) == "a.txt" })
	items = at.items()
	sub, _ := named(items, "a.txt")
	if nested := parentOf(sub); nested.Role != atRoleMenu || nested.Parent != menu.Path {
		t.Errorf("the submenu's entry is in %+v, want a menu under the first menu %v", nested, menu.Path)
	}
	if recent, _ := named(items, "Recent"); !recent.has(atStateExpanded) {
		t.Error("the entry whose submenu is open does not read as expanded")
	}

	var clicked bool
	call := at.conn.Object(at.name, open.Path.Path).Go("org.a11y.atspi.Action.DoAction", 0, make(chan *dbus.Call, 1), int32(0))
	pumpUntil(t, s.a, func() bool { return len(ran) == 1 })
	if err := (<-call.Done).Store(&clicked); err != nil || !clicked || !m.Closed() {
		t.Errorf("DoAction on Open answered %t, %v and left the menu closed %t", clicked, err, m.Closed())
	}
	pumpUntil(t, s.a, func() bool { return focusedName(at.items()) == "File" })
	items = at.items()
	for _, name := range []string{"Open", "Recent", "a.txt"} {
		if it, ok := named(items, name); ok {
			t.Errorf("the closed menu's %+v is still served", it)
		}
	}
	var children int32
	if v, err := at.conn.Object(at.name, window.Path.Path).GetProperty(proto.IfaceAccessible + ".ChildCount"); err != nil || v.Store(&children) != nil || children != 1 {
		t.Errorf("the window has %d children (%v) after the menu closed, want its button", children, err)
	}
}

// The focus is what the keys act on: in the popover that holds the
// keyboard, and back in the window as soon as it starts to go.
func TestTheFocusReadIsWhereTheKeysAct(t *testing.T) {
	s := newPopoverStage(t)
	entry := widget.NewEntry(widget.TextFace{Font: testFace(t), Px: 14}, 0)
	p, _ := s.open(PopoverConfig{Anchor: s.button, Content: widget.NewBox(widget.Column, 0, 0).Append(entry, false), OnClosed: func() {}})
	s.pass(t)
	if got := s.a.Focused(); got != nil {
		t.Errorf("a popover with nothing focused reads %T, want nothing: the window's button gets no key", got)
	}
	if err := s.a.SetFocus(entry); err != nil {
		t.Fatal(err)
	}
	if got := s.a.Focused(); got != widget.Widget(entry) || s.win.router.Focused() != widget.Widget(s.button) {
		t.Errorf("focusing the popover's entry reads %T and left the window on %T", got, s.win.router.Focused())
	}
	list := widget.NewCommandList(widget.TextFace{Font: testFace(t), Px: 14}, widget.CommandGroup{Items: []widget.CommandItem{{Label: "One"}, {Label: "Two"}}})
	nested, _ := s.open(PopoverConfig{Parent: p, Anchor: s.button, Content: widget.NewBox(widget.Column, 0, 0).Append(list, true), OnClosed: func() {}})
	if err := nested.SetFocus(list); err != nil {
		t.Fatal(err)
	}
	list.KeyAction(widget.KeyDown, 0)
	if got := widget.Describe(s.a.Focused()); got.Role != widget.RoleOption || got.Name != "Two" {
		t.Errorf("a dropdown's list reads its focus as %+v, want its option Two", got)
	}
	nested.Dismiss()
	if got := s.a.Focused(); got != widget.Widget(entry) {
		t.Errorf("with the nested popover closed the focus reads %T, want the entry below", got)
	}
	p.exiting = true
	if got := s.a.Focused(); got != widget.Widget(s.button) {
		t.Errorf("with the popover on its way out the focus reads %T, want the window's button", got)
	}
	p.exiting = false
	p.Dismiss()
	if err := s.a.SetFocus(entry); !errors.Is(err, ErrClosed) {
		t.Errorf("focusing a closed popover's entry: %v, want ErrClosed", err)
	}
	if err := s.a.SetFocus(widget.NewEntry(widget.TextFace{Font: testFace(t), Px: 14}, 0)); !errors.Is(err, widget.ErrNotInTree) {
		t.Errorf("focusing a widget of no surface: %v, want ErrNotInTree", err)
	}
}

// A popover is among the roots from when the compositor placed it until
// it starts to go, over the surface it opened from, and each of those is
// marked for the bridge.
func TestAPopoverIsARootWhileItIsOpen(t *testing.T) {
	s := newPopoverStage(t)
	content := widget.NewBox(widget.Column, 0, 0)
	inner := widget.NewBox(widget.Column, 0, 0)
	var p, nested *Popover
	marked := a11yWatch(t)
	window := atspi.Root{Widget: s.win.accessibleRoot()}
	over := atspi.Root{Widget: content, Parent: window.Widget, Origin: widget.Point{X: 30, Y: 40}}
	deep := atspi.Root{Widget: inner, Parent: content, Origin: widget.Point{X: 60, Y: 80}}
	for _, c := range []struct {
		name   string
		before func()
		change func()
		want   []atspi.Root
	}{
		{"placed", func() { p, _ = s.open(PopoverConfig{Anchor: s.button, Content: content, OnClosed: func() {}}) }, func() { s.pass(t) }, []atspi.Root{window, over}},
		{"nested placed", func() {
			nested, _ = s.open(PopoverConfig{Parent: p, Anchor: s.button, Content: inner, OnClosed: func() {}})
		}, func() { s.pass(t) }, []atspi.Root{window, over, deep}},
		{"nested closed", func() {}, func() { nested.Dismiss() }, []atspi.Root{window, over}},
		{"leaving through its exit", func() {}, func() {
			p.exitThrough(func(func()) {}, stillSurface{}, func() {}, func() bool { return true })()
		}, []atspi.Root{window}},
	} {
		c.before()
		marked()
		before := s.a.AppendRoots(nil)
		c.change()
		if got := s.a.AppendRoots(nil); !slices.Equal(got, c.want) || slices.Equal(got, before) {
			t.Errorf("%s: the roots went from %+v to %+v, want %+v", c.name, before, got, c.want)
		}
		if !marked() {
			t.Errorf("%s: nothing marked it", c.name)
		}
	}
}

type stillSurface struct{}

func (stillSurface) SealInput() {}
func (stillSurface) Close()     {}

// Open popovers cost an application no assistive technology reads
// nothing, and one it reads no allocation to list.
func TestOpenPopoversCostNothingWhileNothingIsRead(t *testing.T) {
	s := newPopoverStage(t)
	m := s.openMenu(t, widget.MenuItem{Label: "Recent", Items: []widget.MenuItem{{Label: "a.txt", OnClick: func() {}}}})
	s.pass(t)
	s.key(widget.KeyDown)
	s.key(widget.KeyRight)
	s.pass(t)
	if m.Depth() != 2 {
		t.Fatalf("%d levels open, want 2", m.Depth())
	}
	if s.a.a11y.queue != nil || s.a.a11y.bridge != nil {
		t.Error("a menu opened with no assistive technology listening started the bridge")
	}
	roots := s.a.AppendRoots(nil)
	if len(roots) != 3 {
		t.Fatalf("%d roots, want the window, the menu and its submenu", len(roots))
	}
	if got := testbuild.AllocsPerRun(20, func() { roots = s.a.AppendRoots(roots[:0]); s.a.Focused() }); got != 0 {
		t.Errorf("listing the roots and the focus allocates %.0f times, want none", got)
	}
}

// A popover the compositor moves, as one that opens upward and grows, is
// read where it is now, with what is nested in it; one that stays marks
// nothing.
func TestAMovedPopoverIsReadWhereItIs(t *testing.T) {
	s := newPopoverStage(t)
	label := func(text string) widget.Widget {
		return widget.NewLabel(widget.TextFace{Font: testFace(t), Px: 14}, text, 0)
	}
	outer, inner := label("outer"), label("inner")
	parent, _ := s.open(PopoverConfig{Anchor: s.button, Content: outer, OnClosed: func() {}})
	if _, err := s.open(PopoverConfig{Parent: parent, Anchor: s.button, Content: inner, OnClosed: func() {}}); err != nil {
		t.Fatal(err)
	}
	s.pass(t)
	origins := func() [2]widget.Point {
		roots := s.a.AppendRoots(nil)
		if len(roots) != 3 {
			t.Fatalf("%d roots are read, want the window and two popovers", len(roots))
		}
		return [2]widget.Point{roots[1].Origin, roots[2].Origin}
	}
	if got, want := origins(), [2]widget.Point{{X: 30, Y: 40}, {X: 60, Y: 80}}; got != want {
		t.Fatalf("the popovers are read at %v, want %v", got, want)
	}
	changed, stop := widget.WatchA11y()
	defer stop()
	s.pass(t)
	if len(changed) != 0 {
		t.Error("a pass in which nothing moved marked a change")
	}
	s.a.openPopovers[0].pop.(*fakePopSurface).y = 10
	s.pass(t)
	if got, want := origins(), [2]widget.Point{{X: 30, Y: 10}, {X: 60, Y: 50}}; got != want {
		t.Errorf("after the compositor moved the first the popovers are read at %v, want %v", got, want)
	}
	if at, ok := s.a.surfaceOrigin(outer); !ok || at != (widget.Point{X: 30, Y: 10}) {
		t.Errorf("a morph finds the moved popover at %v (placed %t)", at, ok)
	}
	if len(changed) != 1 {
		t.Error("the move marked no change for an assistive technology")
	}
}

// A dropdown is opened by the action of the combo box it is served as, and
// its list says which option it holds.
func TestADropdownIsOpenedThroughTheBridge(t *testing.T) {
	s := newPopoverStage(t)
	dropdown := widget.NewDropdown(widget.TextFace{Font: testFace(t), Px: 14}, []string{"Light", "Dark"}, 1)
	root := widget.NewBox(widget.Column, 0, 0).Append(dropdown, false)
	widget.SetSurfaceHost(root, stageHost{s})
	widget.SizeWithin(root, widget.Size{W: 400, H: 300})
	root.Arrange(render.Rect{W: 400, H: 300})
	s.win.router = &widget.Router{Root: root}
	at := s.read(t)
	var box atItem
	find := func(expanded bool) func() bool {
		return func() bool {
			items := at.items()
			i := slices.IndexFunc(items, func(it atItem) bool { return it.Role == atRoleComboBox })
			if i < 0 {
				return false
			}
			box = items[i]
			return box.has(atStateExpandable) && box.has(atStateExpanded) == expanded
		}
	}
	pumpUntil(t, s.a, find(false))
	click := func() {
		t.Helper()
		if !slices.Contains(box.Interfaces, "org.a11y.atspi.Action") {
			t.Fatalf("the combo box serves %v, no action", box.Interfaces)
		}
		call := at.conn.Object(at.name, box.Path.Path).Go("org.a11y.atspi.Action.DoAction", 0, make(chan *dbus.Call, 1), int32(0))
		pumpUntil(t, s.a, func() bool { return len(call.Done) == 1 })
		var clicked bool
		if err := (<-call.Done).Store(&clicked); err != nil || !clicked {
			t.Fatalf("DoAction answered %t, %v", clicked, err)
		}
	}
	click()
	pumpUntil(t, s.a, func() bool { return len(s.a.openPopovers) == 1 })
	s.pass(t)
	pumpUntil(t, s.a, find(true))
	checked := map[string]bool{}
	for _, it := range at.items() {
		if it.Role == atRoleListItem {
			checked[it.Name] = it.has(atStateChecked)
		}
	}
	if len(checked) != 2 || checked["Light"] || !checked["Dark"] {
		t.Errorf("the options read as checked %v, want Dark alone", checked)
	}
	click()
	pumpUntil(t, s.a, find(false))
}

// stageHost opens a tree's popovers on the stage.
type stageHost struct{ s *popoverStage }

func (stageHost) OpenMenu(widget.Boundser, widget.TextFace, []widget.MenuItem, widget.MenuOptions) {}

func (stageHost) Focus(widget.Widget) error { return nil }

func (h stageHost) OpenPopover(anchor widget.Boundser, content widget.Widget, opts widget.PopoverOptions) func() {
	p, _ := h.s.open(PopoverConfig{Anchor: anchor, Content: content, OnClosed: opts.OnClosed})
	return p.Close
}
