// Package menutest opens a widget tree's context menus as a user does,
// with a right click, the Menu key or any other input, and reports what
// opened.
package menutest

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

type host struct{ menus [][]widget.MenuItem }

func (h *host) OpenMenu(_ widget.Boundser, _ widget.TextFace, items []widget.MenuItem, _ widget.MenuOptions) {
	h.menus = append(h.menus, items)
}

func (h *host) OpenPopover(widget.Boundser, widget.Widget, widget.PopoverOptions) func() {
	return func() {}
}

func (h *host) Focus(widget.Widget) error { return nil }

func arranged(root widget.Widget, size widget.Size) *widget.Router {
	widget.SizeWithin(root, size)
	widget.ArrangeOwn(root, render.Rect{W: size.W, H: size.H})
	return &widget.Router{Root: root}
}

// Opened runs input over root: the entries of the menu it opened, nil
// when none did.
func Opened(t testing.TB, root widget.Widget, input func()) []widget.MenuItem {
	t.Helper()
	h := &host{}
	widget.SetSurfaceHost(root, h)
	input()
	switch len(h.menus) {
	case 0:
		return nil
	case 1:
		return h.menus[0]
	}
	t.Fatalf("one input opened %d menus", len(h.menus))
	return nil
}

// RightClick lays root out at size and right-clicks the middle of
// target: the entries of the menu that opened, nil when none did.
func RightClick(t testing.TB, root widget.Widget, target widget.Boundser, size widget.Size) []widget.MenuItem {
	t.Helper()
	r := arranged(root, size)
	b := target.Bounds()
	at := widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	return Opened(t, root, func() {
		r.Move(at)
		r.Press(evdev.BTNRight, at, 0, widget.NoInputTime)
		r.Release(evdev.BTNRight, at, widget.NoInputTime)
	})
}

// MenuKey lays root out at size, focuses target and presses the Menu
// key: the entries of the menu that opened, nil when none did.
func MenuKey(t testing.TB, root, target widget.Widget, size widget.Size) []widget.MenuItem {
	t.Helper()
	r := arranged(root, size)
	if err := r.SetFocus(target); err != nil {
		t.Fatalf("focus %T for the Menu key: %v", target, err)
	}
	return Opened(t, root, func() { r.KeyAction(widget.KeyContextMenu, 0) })
}

// Labels are the entries' labels in order, separators as "".
func Labels(items []widget.MenuItem) []string {
	labels := make([]string, len(items))
	for i, it := range items {
		labels[i] = it.Label
	}
	return labels
}

// Entry is the entry labelled label.
func Entry(t testing.TB, items []widget.MenuItem, label string) widget.MenuItem {
	t.Helper()
	i := slices.IndexFunc(items, func(it widget.MenuItem) bool { return it.Label == label })
	if i < 0 {
		t.Fatalf("no %q entry in %q", label, Labels(items))
	}
	return items[i]
}

// Choose runs the entry labelled label, failing when it is disabled.
func Choose(t testing.TB, items []widget.MenuItem, label string) {
	t.Helper()
	it := Entry(t, items, label)
	if !it.Enabled() || it.Run() == nil {
		t.Fatalf("the %q entry is disabled", label)
	}
	it.Run()()
}
