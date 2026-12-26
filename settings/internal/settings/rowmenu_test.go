package settings

import (
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

type menuEntry struct {
	label   string
	enabled bool
}

func menuEntries(items []widget.MenuItem) []menuEntry {
	var out []menuEntry
	for _, it := range items {
		if it.Kind == widget.ItemSeparator {
			out = append(out, menuEntry{label: "-"})
			continue
		}
		out = append(out, menuEntry{it.Label, !it.Disabled})
	}
	return out
}

func rowGroup(rows ...widget.Widget) (*widget.Box, *popoverHost) {
	return hosted(widget.NewItemGroup(rows...))
}

func rightClick(root widget.Widget, target widget.Boundser) {
	r, p := treetest.Pointer(root, target, 800, 600)
	r.Press(evdev.BTNRight, p, 0, widget.NoInputTime)
	r.Release(evdev.BTNRight, p, widget.NoInputTime)
}

func menuKey(t *testing.T, root widget.Widget, focus widget.Widget) {
	t.Helper()
	widget.ArrangeOwn(root, render.Rect{W: 800, H: 600})
	r := &widget.Router{Root: root}
	if err := r.SetFocus(focus); err != nil {
		t.Fatal(err)
	}
	r.KeyAction(widget.KeyContextMenu, 0)
}

func lastMenu(t *testing.T, host *popoverHost, opened int) []widget.MenuItem {
	t.Helper()
	if len(host.menus) != opened {
		t.Fatalf("%d menus opened, want %d", len(host.menus), opened)
	}
	return host.menus[opened-1]
}

func TestAFieldRowsMenuResetsAndCopiesItsValue(t *testing.T) {
	const path = "bar.border-width"
	k := testKit(t, "bar:\n  border-width: 3\n")
	var copied []string
	k.copyText = func(text string) error { copied = append(copied, text); return nil }
	row := newFieldRow(k, k.store, field(path))
	root, host := rowGroup(row.widget())
	tr := locale.T()
	reset, copyValue := tr.Get("settings-reset-setting"), tr.Get("settings-copy-value")

	menuKey(t, root, row.reset.button)
	rightClick(root, row.root.Item)
	items := lastMenu(t, host, 2)
	want := []menuEntry{{reset, true}, {"-", false}, {copyValue, true}}
	if got := menuEntries(host.menus[0]); !slices.Equal(got, want) {
		t.Fatalf("the Menu key on a value off its default opens %v, want %v", got, want)
	}
	if got := menuEntries(items); !slices.Equal(got, want) {
		t.Fatalf("a right click on a value off its default opens %v, want %v", got, want)
	}
	menuRow(t, items, copyValue).OnClick()
	if !slices.Equal(copied, []string{"3"}) {
		t.Errorf("Copy Value copied %q, want the value 3", copied)
	}
	menuRow(t, items, reset).OnClick()
	row.refresh()
	if !k.store.isDefault(path) {
		t.Fatalf("Reset left %v, not the default", k.store.value(path))
	}

	rightClick(root, row.root.Item)
	if got, want := menuEntries(lastMenu(t, host, 3)), []menuEntry{{reset, false}, {"-", false}, {copyValue, true}}; !slices.Equal(got, want) {
		t.Errorf("a value at its default opens %v, want %v", got, want)
	}
}

func TestAFieldRowsCopyThatFailsSaysSoUnderTheRow(t *testing.T) {
	k := testKit(t, "bar:\n  border-width: 3\n")
	k.copyText = func(string) error { return errors.New("no data device") }
	row := newFieldRow(k, k.store, field("bar.border-width"))
	root, host := rowGroup(row.widget())
	rightClick(root, row.root.Item)
	menuRow(t, lastMenu(t, host, 1), locale.T().Get("settings-copy-value")).OnClick()
	if row.root.problem == nil || row.root.problem.Text() != locale.T().Get("settings-row-not-copied") {
		t.Fatal("a failed copy says nothing under the row")
	}
}

func TestASwitchRowsMenuFlipsItsSwitchAndOffersNoCopy(t *testing.T) {
	const path = "bar.dropdown-shadow"
	k := testKit(t, "bar:\n  dropdown-shadow: false\n")
	row := newFieldRow(k, k.store, field(path))
	root, host := rowGroup(row.widget())
	rightClick(root, row.root.Item)
	items := lastMenu(t, host, 1)
	if got, want := menuEntries(items), []menuEntry{{row.root.Title(), true}, {locale.T().Get("settings-reset-setting"), true}}; !slices.Equal(got, want) {
		t.Fatalf("a switch row opens %v, want %v", got, want)
	}
	if it := items[0]; it.Kind != widget.ItemCheck || it.Checked {
		t.Fatalf("the switch's entry is kind %v checked %v, want an unchecked check entry", it.Kind, it.Checked)
	}
	items[0].OnClick()
	if v := k.store.value(path); v != true {
		t.Fatalf("choosing the switch's entry stored %v, want true", v)
	}
	rightClick(root, row.root.Item)
	if it := lastMenu(t, host, 2)[0]; !it.Checked {
		t.Error("the switch's entry does not show the switch on")
	}
	mustPartAt[*toggle](row.ctl.widget()).root.SetEnabled(false)
	rightClick(root, row.root.Item)
	if it := lastMenu(t, host, 3)[0]; !it.Disabled {
		t.Error("a disabled switch's entry is enabled")
	}
}

func TestAListRowsMenuRunsItsButtons(t *testing.T) {
	k := testKit(t, "")
	var ran []string
	edit := k.iconButton(symbolic.Pencil, "settings-mail-servers-edit", func() { ran = append(ran, "edit") })
	signIn := k.secondaryButton("Sign in", func() { ran = append(ran, "sign in") })
	signIn.SetEnabled(false)
	hidden := k.secondaryButton("Hidden", func() { ran = append(ran, "hidden") })
	hidden.SetVisible(false)
	remove := k.removeButton("settings-mail-servers-remove", func() { ran = append(ran, "remove") })
	row := k.row("Work", "me@example.com").withActions(signIn, hidden, edit).withControl(remove)
	root, host := rowGroup(row)
	tr := locale.T()

	rightClick(root, row.Item)
	items := lastMenu(t, host, 1)
	want := []menuEntry{{"Sign in", false}, {tr.Get("settings-mail-servers-edit"), true}, {tr.Get("settings-mail-servers-remove"), true}}
	if got := menuEntries(items); !slices.Equal(got, want) {
		t.Fatalf("the row opens %v, want %v", got, want)
	}
	menuRow(t, items, "Sign in").OnClick()
	menuRow(t, items, tr.Get("settings-mail-servers-edit")).OnClick()
	menuRow(t, items, tr.Get("settings-mail-servers-remove")).OnClick()
	if !slices.Equal(ran, []string{"edit", "remove"}) {
		t.Errorf("choosing the entries ran %q, want edit and remove alone", ran)
	}

	menuKey(t, root, edit)
	if got := menuEntries(lastMenu(t, host, 2)); !slices.Equal(got, want) {
		t.Errorf("the Menu key opens %v, want %v", got, want)
	}
}

func TestARightClickOffACommandOpensNothing(t *testing.T) {
	k := testKit(t, "")
	plain := k.row("Plain", "nothing to do")
	acting := k.row("Acting", "").withControl(k.secondaryButton("Go", func() {}))
	group := widget.NewItemGroup(plain, acting)
	root, host := hosted(group)
	rightClick(root, plain.Item)
	widget.ArrangeOwn(root, render.Rect{W: 800, H: 600})
	r := &widget.Router{Root: root}
	b := group.Bounds()
	r.Press(evdev.BTNRight, widget.Point{X: b.X + b.W + 5, Y: b.Y + b.H + 5}, 0, widget.NoInputTime)
	if len(host.menus) != 0 {
		t.Errorf("a row without a command and empty space opened %v", host.menus)
	}
}
