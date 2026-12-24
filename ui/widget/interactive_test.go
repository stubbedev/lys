package widget

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
)

// Regression: presses on a label inside a control used to be classified
// as chrome by demos checking the deepest hovered widget, so clicks on
// buttons-over-text, list rows, and scroll areas started an interactive
// window move instead of reaching the widget. IsInteractive must walk
// the parent chain.
func TestIsInteractive(t *testing.T) {
	face := entryFace(t)

	t.Run("nil is not interactive", func(t *testing.T) {
		if IsInteractive(nil, Point{}) {
			t.Error("nil classified as interactive")
		}
	})

	t.Run("a bare label is chrome", func(t *testing.T) {
		l := NewLabel(TextFace{Font: face, Px: 12}, "chrome", render.RGB(255, 255, 255))
		l.Arrange(render.Rect{X: 0, Y: 0, W: 50, H: 20})
		if IsInteractive(l, Point{X: 5, Y: 5}) {
			t.Error("bare label classified as interactive")
		}
	})

	t.Run("a label inside a button is interactive", func(t *testing.T) {
		lbl := NewLabel(TextFace{Font: face, Px: 15}, "click me", render.RGB(255, 255, 255))
		btn := NewButton(NewBox(Row, 8, 0).Append(lbl, false), 10, 8)
		root := NewBox(Column, 0, 0).Append(btn, false)
		SizeWithin(root, Size{W: 200, H: 100})
		root.Arrange(render.Rect{X: 0, Y: 0, W: 200, H: 100})
		bb := btn.Bounds()
		p := Point{X: bb.X + bb.W/2, Y: bb.Y + bb.H/2}
		over := root.HitTest(p)
		if _, ok := over.(*Button); !ok {
			t.Fatalf("button center hit %T, want the button", over)
		}
		if !IsInteractive(over, p) {
			t.Error("button not classified as interactive")
		}
	})

	t.Run("a row inside a scroll is interactive", func(t *testing.T) {
		list := NewBox(Column, 4, 0)
		for range 8 {
			list.Append(NewLabel(TextFace{Font: face, Px: 12}, "server-01.example", render.RGB(255, 255, 255)), false)
		}
		sc := NewScroll(list)
		root := NewBox(Column, 0, 0).Append(sc, true)
		SizeWithin(root, Size{W: 200, H: 120})
		root.Arrange(render.Rect{X: 0, Y: 0, W: 200, H: 120})
		b := sc.Bounds()
		p := Point{X: b.X + 5, Y: b.Y + 5}
		over := root.HitTest(p)
		if !IsInteractive(over, p) {
			t.Errorf("list row hit %T classified as chrome; a press would move the window", over)
		}
	})
}

// Regression: Switch and CheckButton used to expose Click(), which the
// Router never invokes, so they were dead to every click.
func TestTogglesReceiveRouterClicks(t *testing.T) {
	sw := NewSwitch(true)
	root := NewBox(Column, 0, 0).Append(sw, false)
	SizeWithin(root, Size{W: 60, H: 40})
	root.Arrange(render.Rect{X: 0, Y: 0, W: 60, H: 40})
	r := &Router{Root: root}
	p := Point{X: sw.Bounds().X + 5, Y: sw.Bounds().Y + 5}
	r.Move(p)
	r.Press(evdev.BTNLeft, p, 0, NoInputTime)
	r.Release(evdev.BTNLeft, p, NoInputTime)
	if sw.On() {
		t.Error("click did not toggle the switch off")
	}
	r.Press(evdev.BTNLeft, p, 0, NoInputTime)
	r.Release(evdev.BTNLeft, p, NoInputTime)
	if !sw.On() {
		t.Error("second click did not toggle the switch back on")
	}

	check := NewCheckButton(false)
	root2 := NewBox(Column, 0, 0).Append(check, false)
	SizeWithin(root2, Size{W: 60, H: 40})
	root2.Arrange(render.Rect{X: 0, Y: 0, W: 60, H: 40})
	r2 := &Router{Root: root2}
	p2 := Point{X: check.Bounds().X + 5, Y: check.Bounds().Y + 5}
	r2.Move(p2)
	r2.Press(evdev.BTNLeft, p2, 0, NoInputTime)
	r2.Release(evdev.BTNLeft, p2, NoInputTime)
	if !check.Checked() {
		t.Error("click did not check the checkbox")
	}
}

// clickCounter is a custom Clicker, none of the kit's controls.
type clickCounter struct {
	solidLeaf
	clicks int
}

func (c *clickCounter) HitTest(p Point) Widget { return c.HitLeaf(c, p) }
func (c *clickCounter) ClickAt(Point)          { c.clicks++ }

// pressCounter takes a press and its drag but no click, as a slider
// does.
type pressCounter struct {
	solidLeaf
	presses int
}

func (c *pressCounter) HitTest(p Point) Widget { return c.HitLeaf(c, p) }
func (c *pressCounter) PressAt(Point)          { c.presses++ }
func (c *pressCounter) DragMove(Point)         {}

// selectableHost is a selectable container holding one child: the row
// or child at index 0 of a ListBox or a FlowBox.
type selectableHost struct {
	name string
	add  func(child Widget) (root Widget, selected func() int)
}

func selectableHosts() []selectableHost {
	return []selectableHost{
		{name: "list box row", add: func(child Widget) (Widget, func() int) {
			l := NewListBox()
			l.Append(child)
			return l, l.Selected
		}},
		{name: "flow box child", add: func(child Widget) (Widget, func() int) {
			f := NewFlowBox(0, 0)
			f.Append(child)
			return f, f.Selected
		}},
	}
}

// arrangedRouter arranges root and routes its pointer input.
func arrangedRouter(root Widget) *Router {
	SizeWithin(root, Size{W: 800, H: 600})
	root.Arrange(render.Rect{W: 800, H: 600})
	return &Router{Root: root}
}

// A control inside a selectable row or flow box child takes its own
// press, whatever its concrete type, and the row does not select: the
// containers ask the router's own rule, not a list of kit types.
func TestSelectableContainersLeaveEveryControlItsPress(t *testing.T) {
	face := entryFace(t)
	for _, host := range selectableHosts() {
		t.Run(host.name+": a toggle button toggles", func(t *testing.T) {
			tb := NewToggleButton(NewLabel(TextFace{Font: face, Px: 12}, "bold", render.RGB(255, 255, 255)), 4, 4)
			root, selected := host.add(NewBox(Row, 4, 0).Append(NewLabel(TextFace{Font: face, Px: 12}, "row", render.RGB(255, 255, 255)), false).Append(tb, false))
			clickAt(arrangedRouter(root), tb)
			if !tb.Active() {
				t.Error("the toggle button did not toggle")
			}
			if selected() != -1 {
				t.Errorf("selected = %d, want none", selected())
			}
		})
		t.Run(host.name+": a spin button steps", func(t *testing.T) {
			sp := NewSpinButton(TextFace{Font: face, Px: 12}, render.RGB(255, 255, 255), 0, 10, 1, 0)
			root, selected := host.add(NewBox(Row, 4, 0).Append(NewLabel(TextFace{Font: face, Px: 12}, "row", render.RGB(255, 255, 255)), false).Append(sp, false))
			r := arrangedRouter(root)
			up := sp.trailingRect()
			p := Point{X: up.X + up.W/2, Y: up.Y + up.H/4}
			r.Move(p)
			r.Press(evdev.BTNLeft, p, 0, NoInputTime)
			r.Release(evdev.BTNLeft, p, NoInputTime)
			if sp.Value() != 1 {
				t.Errorf("value = %v, want 1 after a click on the up stepper", sp.Value())
			}
			if selected() != -1 {
				t.Errorf("selected = %d, want none", selected())
			}
		})
		t.Run(host.name+": a calendar picks the day", func(t *testing.T) {
			first, day := Date{2026, time.March, 1}, Date{2026, time.March, 18}
			cal := NewCalendar(TextFace{Font: face, Px: 13}, Date{}, first)
			root, selected := host.add(NewBox(Row, 4, 0).Append(NewLabel(TextFace{Font: face, Px: 12}, "row", render.RGB(255, 255, 255)), false).Append(cal, false))
			r := arrangedRouter(root)
			p := center(t, cal, day)
			r.Move(p)
			r.Press(evdev.BTNLeft, p, 0, NoInputTime)
			r.Release(evdev.BTNLeft, p, NoInputTime)
			if cal.Selection() != day {
				t.Errorf("calendar selection = %v, want %v", cal.Selection(), day)
			}
			if selected() != -1 {
				t.Errorf("selected = %d, want none", selected())
			}
		})
		t.Run(host.name+": a custom clicker clicks", func(t *testing.T) {
			c := &clickCounter{sz: Size{W: 20, H: 20}}
			root, selected := host.add(NewBox(Row, 4, 0).Append(NewLabel(TextFace{Font: face, Px: 12}, "row", render.RGB(255, 255, 255)), false).Append(c, false))
			clickAt(arrangedRouter(root), c)
			if c.clicks != 1 {
				t.Errorf("clicks = %d, want 1", c.clicks)
			}
			if selected() != -1 {
				t.Errorf("selected = %d, want none", selected())
			}
		})
		t.Run(host.name+": a custom pressable hears the press", func(t *testing.T) {
			c := &pressCounter{sz: Size{W: 20, H: 20}}
			root, selected := host.add(NewBox(Row, 4, 0).Append(NewLabel(TextFace{Font: face, Px: 12}, "row", render.RGB(255, 255, 255)), false).Append(c, false))
			clickAt(arrangedRouter(root), c)
			if c.presses != 1 {
				t.Errorf("presses = %d, want 1", c.presses)
			}
			if selected() != -1 {
				t.Errorf("selected = %d, want none", selected())
			}
		})
	}
}

// boundedWidget is a widget with its arranged rect.
type boundedWidget interface {
	Widget
	Boundser
}

// A part of a selectable row that takes no pointer input of its own -
// a label, an icon, a rich label that is neither selectable nor holds
// a link - selects the row.
func TestSelectableContainersSelectOverInertParts(t *testing.T) {
	face := entryFace(t)
	for _, host := range selectableHosts() {
		for _, part := range []struct {
			name string
			make func() boundedWidget
		}{
			{"label", func() boundedWidget { return NewLabel(TextFace{Font: face, Px: 12}, "row", render.RGB(255, 255, 255)) }},
			{"icon", func() boundedWidget { return NewSymbol(SymbolChevronUp, 16) }},
			{"rich label", func() boundedWidget {
				return NewRichLabel(TextFace{Font: face, Px: 12}, "<b>row</b>", render.RGB(255, 255, 255))
			}},
		} {
			t.Run(host.name+": "+part.name, func(t *testing.T) {
				w := part.make()
				tb := NewToggleButton(NewLabel(TextFace{Font: face, Px: 12}, "bold", render.RGB(255, 255, 255)), 4, 4)
				root, selected := host.add(NewBox(Row, 4, 0).Append(w, false).Append(tb, false))
				clickAt(arrangedRouter(root), w)
				if selected() != 0 {
					t.Errorf("selected = %d, want the row", selected())
				}
				if tb.Active() {
					t.Error("the press on the row reached its toggle button")
				}
			})
		}
	}
}
