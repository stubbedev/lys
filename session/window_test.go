package session

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/dbusx"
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
}

func (n node) String() string {
	return fmt.Sprintf("%s%s %q", strings.Repeat("  ", n.depth), n.role, n.name)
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
	"text frame", "list", "list item", "menu", "menu item", "check menu item", "radio menu item", "page tab list", "calendar", "color chooser",
}

// named fails for every control without a name, once the window holds still
// for as long as it takes to read all of it.
func (w *window) named() {
	w.d.t.Helper()
	var nodes []node
	waittest.UntilShowingSlow(w.d.t, func() bool {
		var err error
		nodes, err = w.nodes()
		if dbusx.Gone(err) {
			w.d.t.Fatalf("%s ended, and the programs said %q", w.app.component, w.d.said())
		}
		return err == nil
	}, "all of "+w.app.component+" to be read", w.tree)
	for _, n := range nodes {
		if n.name == "" && slices.Contains(controls, n.role) {
			w.d.t.Errorf("a %s of %s has no name:\n%s", n.role, w.app.component, w.tree())
			return
		}
	}
}

// anything is the role that find takes for a thing of any.
const anything = ""

// find waits for the thing of role whose name begins with name.
func (w *window) find(role, name string) node {
	w.d.t.Helper()
	var found node
	waittest.UntilShowingSlow(w.d.t, func() bool {
		nodes, err := w.nodes()
		if dbusx.Gone(err) {
			w.d.t.Fatalf("%s ended, and the programs said %q", w.app.component, w.d.said())
		}
		for _, n := range nodes {
			if (role == anything || n.role == role) && strings.HasPrefix(n.name, name) {
				found = n
				return true
			}
		}
		return false
	}, fmt.Sprintf("the %s %q in %s", role, name, w.app.component), w.tree)
	return found
}

// at is where the middle of n is on the output.
func (w *window) at(n node) image.Point {
	w.d.t.Helper()
	r, err := n.Extents()
	if err != nil {
		w.d.t.Fatal(err)
	}
	open := w.d.windows(w.app)
	now := slices.IndexFunc(open, func(o wmipc.Window) bool { return o.ID == w.ID })
	if now < 0 {
		w.d.t.Fatalf("the window of %s is gone", w.app.component)
	}
	at := open[now].Rect
	return image.Pt(at.X+(r.Min.X+r.Max.X)/2, at.Y+(r.Min.Y+r.Max.Y)/2)
}

// click presses the thing of role whose name begins with name.
func (w *window) click(role, name string) {
	w.d.t.Helper()
	p := w.at(w.find(role, name))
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
