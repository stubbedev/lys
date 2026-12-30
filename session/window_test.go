package session

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/ui/atspitest"
)

// window is an app's window, and what a screen reader finds in it.
type window struct {
	wmipc.Window
	d    *desktop
	app  app
	root atspitest.Accessible
}

// node is one thing in a window as a screen reader tells it.
type node struct {
	atspitest.Accessible
	role, name string
	depth      int
	// place is which of how many an item of a list says that it is, zero for one
	// that says none, as of days without end, and selected whether it is.
	place    [2]int
	selected bool
}

func (n node) String() string {
	return fmt.Sprintf("%s%s %q", strings.Repeat("  ", n.depth), n.role, n.name)
}

const listItem = "list item"

func (n *node) readItem() error {
	attributes, err := n.Attributes()
	if err != nil {
		return err
	}
	for i, name := range []string{"posinset", "setsize"} {
		if attributes[name] == "" {
			continue
		}
		if n.place[i], err = strconv.Atoi(attributes[name]); err != nil {
			return fmt.Errorf("the %s of the item %q: %w", name, n.name, err)
		}
	}
	n.selected, err = n.Selected()
	return err
}

// nodes is the window's tree, each thing before what is in it.
func (w *window) nodes() ([]node, error) {
	var out []node
	var walk func(a atspitest.Accessible, depth int) error
	walk = func(a atspitest.Accessible, depth int) error {
		n := node{Accessible: a, depth: depth}
		var err error
		if n.role, err = a.Role(); err != nil {
			return err
		}
		if n.name, err = a.Name(); err != nil {
			return err
		}
		if n.role == listItem {
			if err := n.readItem(); err != nil {
				return err
			}
		}
		out = append(out, n)
		children, err := a.Children()
		if err != nil {
			return err
		}
		for _, child := range children {
			if err := walk(child, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	return out, walk(w.root, 0)
}

// focus gives the window the keyboard.
func (w *window) focus() {
	w.d.t.Helper()
	w.d.lysctl("window", "focus", fmt.Sprint(w.ID))
}

// active waits until a screen reader is in the window and in none of others.
func (w *window) active(others ...*window) {
	w.d.t.Helper()
	w.isActive(true)
	for _, other := range others {
		other.isActive(false)
	}
}

func (w *window) isActive(want bool) {
	w.d.t.Helper()
	w.reads(func(nodes []node) (bool, error) {
		if len(nodes) < 2 {
			return false, nil
		}
		active, err := nodes[1].Active()
		return active == want, err
	}, fmt.Sprintf("the window of %s to say that it is active: %t", w.app.component, want), w.tree)
}

// tree is the window's tree in words.
func (w *window) tree() string {
	nodes, err := w.nodes()
	if err != nil {
		return err.Error()
	}
	var out strings.Builder
	for _, n := range nodes {
		fmt.Fprintln(&out, n)
	}
	return out.String()
}

// controls are the roles of what a user acts on, which a screen reader can only
// offer by its name.
var controls = []string{
	"push button", "toggle button", "check box", "radio button", "switch", "slider", "combo box", "entry", "password text",
	"text frame", "list", listItem, "menu", "menu item", "check menu item", "radio menu item", "page tab list", "calendar", "color chooser",
}

// within are the nodes in the i-th.
func within(nodes []node, i int) []node {
	in := nodes[i+1:]
	if end := slices.IndexFunc(in, func(n node) bool { return n.depth <= nodes[i].depth }); end >= 0 {
		return in[:end]
	}
	return in
}

// readable fails for what a screen reader cannot tell of the window: which app
// it is of, its title, a control without a name, an item of a list that is read
// twice or does not say which it is.
func (w *window) readable() {
	w.d.t.Helper()
	var nodes []node
	w.reads(func(now []node) (bool, error) {
		nodes = now
		open := w.d.windows(w.app)
		return len(open) == 1 && len(nodes) > 1 && nodes[1].role == "frame" && nodes[1].name == open[0].Title, nil
	}, "the window of "+w.app.component+" to be a frame of its title", func() string { return fmt.Sprintf("%+v\n%s", w.d.windows(w.app), w.tree()) })
	if want := w.d.called(w.app); nodes[0].role != "application" || nodes[0].name != want {
		w.d.t.Errorf("%s is the %s %q, want the application %q", w.app.component, nodes[0].role, nodes[0].name, want)
	}
	for i, n := range nodes {
		said := n.name
		if n.role == listItem {
			said = w.item(n, within(nodes, i))
		}
		if said == "" && slices.Contains(controls, n.role) {
			w.d.t.Errorf("a %s of %s has no name:\n%s", n.role, w.app.component, w.tree())
			return
		}
	}
}

// item is what the item n of a list, with in in it, is called: by its name, or by
// the control that it is.
func (w *window) item(n node, in []node) string {
	w.d.t.Helper()
	if at, of := n.place[0], n.place[1]; at > of || (at < 1 && (of > 0 || n.selected)) {
		w.d.t.Errorf("the item %q of %s says that it is %d of %d", n.name, w.app.component, at, of)
	}
	if n.name == "" && len(in) > 0 {
		return in[0].name
	}
	if slices.ContainsFunc(in, func(part node) bool { return part.name == n.name }) {
		w.d.t.Errorf("the item %q of %s is read twice:\n%s", n.name, w.app.component, w.tree())
	}
	return n.name
}

// selection waits until a list says which of its items is selected.
func (w *window) selection() {
	w.d.t.Helper()
	w.reads(func(nodes []node) (bool, error) {
		return slices.ContainsFunc(nodes, func(n node) bool { return n.selected }), nil
	}, "a selected item in a list of "+w.app.component, w.tree)
}

// anything is the role that find takes for a thing of any.
const anything = ""

// reads reads the window until cond holds of what is in it. What cannot be read
// went while the window changed, and is read again, unless its program ended.
func (w *window) reads(cond func(nodes []node) (bool, error), what string, state func() string) {
	w.d.t.Helper()
	waittest.UntilShowingSlow(w.d.t, func() bool {
		nodes, err := w.nodes()
		holds := false
		if err == nil {
			holds, err = cond(nodes)
		}
		if err != nil {
			w.d.runs(w.app, w.Window)
		}
		return err == nil && holds
	}, what, state)
}

// finds is where in nodes the thing of role is whose name begins with name, -1
// for nowhere.
func finds(nodes []node, role, name string) int {
	return slices.IndexFunc(nodes, func(n node) bool { return (role == anything || n.role == role) && strings.HasPrefix(n.name, name) })
}

// find waits for the thing of role whose name begins with name.
func (w *window) find(role, name string) {
	w.d.t.Helper()
	w.reads(func(nodes []node) (bool, error) { return finds(nodes, role, name) >= 0, nil }, fmt.Sprintf("the %s %q in %s", role, name, w.app.component), w.tree)
}

// at is where the middle of the thing of role whose name begins with name is on
// the output, once the window has laid out what is in it for the size it has.
func (w *window) at(role, name string) image.Point {
	w.d.t.Helper()
	var frame, bounds, thing image.Rectangle
	w.reads(func(nodes []node) (bool, error) {
		i := finds(nodes, role, name)
		if i < 1 {
			return false, nil
		}
		var err error
		if frame, err = nodes[1].Extents(); err != nil {
			return false, err
		}
		bounds = w.bounds()
		thing, err = nodes[i].Extents()
		return frame.Size() == bounds.Size(), err
	}, fmt.Sprintf("the %s %q laid out in %s", role, name, w.app.component), func() string { return fmt.Sprintf("the frame is %v in the window %v\n%s", frame, bounds, w.tree()) })
	return bounds.Min.Add(thing.Min.Add(thing.Max).Div(2))
}

// bounds is where the window is on the output now.
func (w *window) bounds() image.Rectangle {
	w.d.t.Helper()
	open := w.d.windows(w.app)
	now := slices.IndexFunc(open, func(o wmipc.Window) bool { return o.ID == w.ID })
	if now < 0 {
		w.d.t.Fatalf("the window of %s is gone", w.app.component)
	}
	r := open[now].Rect
	return image.Rect(r.X, r.Y, r.X+r.Width, r.Y+r.Height)
}

// click presses the thing of role whose name begins with name.
func (w *window) click(role, name string) {
	w.d.t.Helper()
	p := w.at(role, name)
	if err := w.d.seat.ClickAt(p.X, p.Y, evdev.BTNLeft); err != nil {
		w.d.t.Fatal(err)
	}
}

// combo presses key with Ctrl held.
func (w *window) combo(key uint32) {
	w.d.t.Helper()
	if err := w.d.seat.Combo(key); err != nil {
		w.d.t.Fatal(err)
	}
}

// comboShift presses key with Ctrl and Shift held.
func (w *window) comboShift(key uint32) {
	w.d.t.Helper()
	if err := w.d.seat.ComboShift(key); err != nil {
		w.d.t.Fatal(err)
	}
}

func (w *window) typeText(text string) {
	w.d.t.Helper()
	if err := w.d.seat.TypeText(text); err != nil {
		w.d.t.Fatal(err)
	}
}

func (w *window) tap(key uint32) {
	w.d.t.Helper()
	if err := w.d.seat.Tap(key); err != nil {
		w.d.t.Fatal(err)
	}
}

// close closes the window as its close button would, and waits for its program
// to end.
func (w *window) close() {
	w.d.t.Helper()
	w.d.lysctl("window", "close", fmt.Sprint(w.ID))
	waittest.UntilShowingSlow(w.d.t, func() bool {
		_, runs := w.d.running()[int(w.PID)]
		return len(w.d.windows(w.app)) == 0 && !runs
	}, w.app.component+" to close and end", func() string { return fmt.Sprint(w.d.running()) })
}
