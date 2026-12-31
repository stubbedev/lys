package quicklook

import (
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/internal/thumbset"
	"github.com/stubbedev/lys/shell/shell/filebrowser/browsertest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const sheetW, sheetH = 800, 600

func (h *harness) openSelection(items []Item, at int) *fakeWindow {
	h.t.Helper()
	n := len(h.windows)
	h.q.OpenSelection(items, at, Look{Arrow: func(sym xkb.Keysym) { h.arrows = append(h.arrows, sym) }, Closed: func() { h.closed++ }})
	waittest.UntilShowing(h.t, func() bool {
		h.pump()
		return len(h.windows) > n
	}, "Quick Look's window", func() string { return h.q.view.Renderer().String() })
	return h.windows[len(h.windows)-1]
}

func (h *harness) texts(names ...string) []Item {
	items := make([]Item, len(names))
	for i, name := range names {
		items[i] = Item{Path: h.write(name, []byte(name))}
	}
	return items
}

func (h *harness) indexed() bool { return h.q.cur != nil && h.q.cur.indexed }

func (h *harness) layOut() { widget.ArrangeOwn(h.q.root, render.Rect{W: sheetW, H: sheetH}) }

func (h *harness) focused() int { return h.q.sheet.grid.Selected() }

func TestASelectionStepsThroughItselfAndShowsItsIndexSheet(t *testing.T) {
	h := newHarness(t, options{})
	items := h.texts("a.txt", "b.txt", "c.txt")
	w := h.openSelection(items, 1)
	if !h.q.toSheet.Visible() || h.indexed() {
		t.Fatalf("a selection of three shows its toggle %v, its sheet %v; want the toggle and the item", h.q.toSheet.Visible(), h.indexed())
	}
	w.key(xkb.KeyRight, 0)
	if h.q.view.Path() != items[2].Path || len(h.arrows) != 0 {
		t.Fatalf("Right showed %s and stepped the host %v, want c.txt and no host step", h.q.view.Path(), h.arrows)
	}
	w.key(xkb.KeyDown, 0)
	if h.q.view.Path() != items[2].Path {
		t.Errorf("Down past the last item showed %s", h.q.view.Path())
	}

	w.press('2', app.ModCtrl)
	if !h.indexed() || !h.q.sheet.root.Visible() || h.q.item.Visible() {
		t.Fatalf("Ctrl+2: sheet %v shown %v, item shown %v", h.indexed(), h.q.sheet.root.Visible(), h.q.item.Visible())
	}
	if i18n.Unisolated(w.title) != "3 items" || h.focused() != 2 || h.q.view.Path() != "" {
		t.Errorf("the sheet is titled %q at %d over a view of %q, want 3 items at the item shown, 2, and the view closed", w.title, h.focused(), h.q.view.Path())
	}
	if want := image.Pt(1920*7/10, 1080*7/10); w.size != want {
		t.Errorf("the sheet's window is %v, want most of the output, %v", w.size, want)
	}
	if w.router.Focused() != widget.Widget(h.q.sheet.grid) {
		t.Errorf("the keyboard is with %T, want the sheet's grid", w.router.Focused())
	}
	h.layOut()
	w.press(xkb.KeyLeft, 0)
	w.press(xkb.KeyLeft, 0)
	if h.focused() != 0 || !h.indexed() || len(h.arrows) != 0 {
		t.Fatalf("two Lefts in the sheet focus %d (sheet %v, host stepped %v), want the first item in the sheet", h.focused(), h.indexed(), h.arrows)
	}
	w.press(xkb.KeyReturn, 0)
	if h.indexed() || h.q.view.Path() != items[0].Path || w.title != "a.txt" {
		t.Fatalf("Return showed %q titled %q, sheet %v; want a.txt", h.q.view.Path(), w.title, h.indexed())
	}

	w.press('2', app.ModCtrl)
	w.press(xkb.KeyRight, 0)
	w.press(xkb.KeySpace, 0)
	if h.indexed() || h.q.view.Path() != items[1].Path || w.closed {
		t.Fatalf("Space in the sheet showed %q, sheet %v, closed %v; want b.txt", h.q.view.Path(), h.indexed(), w.closed)
	}

	w.press('2', app.ModCtrl)
	w.press('1', app.ModCtrl)
	if h.indexed() || h.q.view.Path() != items[1].Path {
		t.Errorf("Ctrl+1 back from the sheet showed %q, want the item it showed, b.txt", h.q.view.Path())
	}

	w.press('2', app.ModCtrl)
	h.layOut()
	cells := h.q.sheet.grid.Children()
	r, p := treetest.Pointer(h.q.root, cells[2].(widget.Boundser), sheetW, sheetH)
	r.Press(evdev.BTNLeft, p, 0, 0)
	r.Release(evdev.BTNLeft, p, 0)
	if h.indexed() || h.q.view.Path() != items[2].Path {
		t.Errorf("a click on the third cell showed %q, sheet %v; want c.txt", h.q.view.Path(), h.indexed())
	}

	w.press('2', app.ModCtrl)
	w.press(xkb.KeyEscape, 0)
	if !w.closed || h.closed != 1 || h.indexed() || h.q.sheet.root.Visible() || h.q.toSheet.Visible() {
		t.Errorf("Escape in the sheet: closed %v (%d), sheet %v shown %v, toggle %v", w.closed, h.closed, h.indexed(), h.q.sheet.root.Visible(), h.q.toSheet.Visible())
	}
}

func TestTheToggleButtonsShowAndLeaveTheSheet(t *testing.T) {
	h := newHarness(t, options{})
	items := h.texts("a.txt", "b.txt")
	w := h.openSelection(items, 1)
	h.q.toSheet.OnClick()
	if !h.indexed() || h.focused() != 1 {
		t.Fatalf("the title strip's button showed the sheet %v at %d", h.indexed(), h.focused())
	}
	back := shown[*widget.Button](h.q.sheet.strip)
	if len(back) != 1 {
		t.Fatalf("the sheet's strip shows %d buttons, want the one back to the item", len(back))
	}
	back[0].OnClick()
	if h.indexed() || h.q.view.Path() != items[1].Path || w.title != "b.txt" {
		t.Errorf("the sheet's button showed %q titled %q, sheet %v; want b.txt", h.q.view.Path(), w.title, h.indexed())
	}
	w.cfg.OnPress(evdev.BTNLeft, h.q.sheet.strip)
	if w.moves != 1 {
		t.Errorf("a press on the sheet's strip began %d moves, want 1", w.moves)
	}
}

func TestOneItemOrNoneHasNoIndexSheet(t *testing.T) {
	h := newHarness(t, options{})
	one := h.texts("a.txt")
	for _, c := range []struct {
		name string
		open func() *fakeWindow
	}{
		{"Open", func() *fakeWindow { return h.open(one[0].Path) }},
		{"a selection of one", func() *fakeWindow { return h.openSelection(one, 0) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := c.open()
			w.press('2', app.ModCtrl)
			if h.q.toSheet.Visible() || h.indexed() || h.q.sheet.root.Visible() {
				t.Errorf("one item offers the sheet %v, shows it %v", h.q.toSheet.Visible(), h.indexed())
			}
			w.key(xkb.KeyRight, 0)
			if !slices.Equal(h.arrows, []xkb.Keysym{xkb.KeyRight}) {
				t.Errorf("Right over one item stepped the host %v, want Right", h.arrows)
			}
			h.arrows = nil
			h.q.Close()
		})
	}

	windows := len(h.windows)
	h.q.OpenSelection(nil, 0, Look{})
	h.q.OpenSelection(h.texts("a.txt", "b.txt"), 2, Look{})
	h.q.OpenSelection(h.texts("a.txt", "b.txt"), -1, Look{})
	h.pump()
	if h.q.Shown() || len(h.windows) != windows {
		t.Errorf("an empty selection or one opened outside it opened Quick Look (%d windows)", len(h.windows)-windows)
	}
}

func TestShowingOneItemDropsTheSelectionAndItsSheet(t *testing.T) {
	h := newHarness(t, options{})
	items := h.texts("a.txt", "b.txt", "c.txt")
	w := h.openSelection(items, 0)
	w.press('2', app.ModCtrl)
	other := h.texts("d.txt")[0]
	h.q.Show(other)
	if h.indexed() || h.q.toSheet.Visible() || h.q.view.Path() != other.Path {
		t.Fatalf("Show of one item left the sheet %v, the toggle %v, showing %q", h.indexed(), h.q.toSheet.Visible(), h.q.view.Path())
	}
	w.key(xkb.KeyRight, 0)
	if !slices.Equal(h.arrows, []xkb.Keysym{xkb.KeyRight}) {
		t.Errorf("Right after Show stepped the host %v, want Right", h.arrows)
	}

	h.q.ShowSelection(items, 2)
	if !h.q.toSheet.Visible() || h.q.view.Path() != items[2].Path {
		t.Errorf("ShowSelection showed %q with the toggle %v, want c.txt and the toggle", h.q.view.Path(), h.q.toSheet.Visible())
	}
}

func TestTheSheetShowsThumbnailsAndAnIconForAFailedOne(t *testing.T) {
	h := newHarness(t, options{thumbnails: true})
	picture := h.pictureNamed("photo.png", 64, 48)
	broken := h.write("broken.png", []byte("not a picture"))
	w := h.openSelection([]Item{{Path: picture}, {Path: broken}}, 0)
	w.press('2', app.ModCtrl)
	h.layOut()
	h.pump()
	waittest.Until(t, func() bool {
		h.pump()
		return h.q.sheet.thumbs.Waiting() == 0
	}, "the cells' thumbnail lookups")
	if slots := treetest.All[*thumbset.Slot](h.q.sheet.grid); len(slots) != 1 || slots[0].Name() != h.db.FileIcon(h.db.TypeByName(broken)) {
		t.Errorf("after the lookups the sheet shows %d icons awaiting a thumbnail, want the broken picture's icon alone", len(slots))
	}
	h.q.sheet.grid.Refresh()
	h.layOut()
	cells := h.q.sheet.grid.Children()
	if len(cells) != 2 {
		t.Fatalf("the sheet shows %d cells, want 2", len(cells))
	}
	if pics := treetest.All[*thumbset.Picture](cells[0]); len(pics) != 1 {
		t.Errorf("the picture's cell shows %d thumbnails, want 1", len(pics))
	}
	icons := treetest.All[*widget.Icon](cells[1])
	if len(treetest.All[*thumbset.Picture](cells[1])) != 0 || len(icons) != 1 || icons[0].Name() != h.db.FileIcon(h.db.TypeByName(broken)) {
		t.Errorf("the broken picture's cell shows %d icons (%v), want its type's icon alone", len(icons), icons)
	}
	if live := h.thumbs.Live(); live != 1 {
		t.Errorf("%d thumbnails allocated in the sheet, want the picture's", live)
	}
	w.press('1', app.ModCtrl)
	if live := h.thumbs.Live(); live != 0 || len(h.forgot) != 1 {
		t.Errorf("leaving the sheet left %d thumbnails allocated and forgot %d, want none and the one", live, len(h.forgot))
	}
}

func TestALargeSelectionBuildsAndLooksUpOnlyTheCellsInView(t *testing.T) {
	h := newHarness(t, options{thumbnails: true})
	dir := t.TempDir()
	items := make([]Item, 5000)
	for i := range items {
		items[i] = Item{Path: filepath.Join(dir, fmt.Sprintf("%04d.png", i))}
	}
	w := h.openSelection(items, 0)
	w.press('2', app.ModCtrl)
	h.layOut()
	h.pump()
	cells := len(h.q.sheet.grid.Children())
	if cells == 0 || cells > 100 {
		t.Fatalf("the sheet of %d items built %d cells, want those in view", len(items), cells)
	}
	waittest.Until(t, func() bool { h.pump(); return h.q.sheet.thumbs.Waiting() == 0 }, "the lookups in view")
	if looked := h.q.sheet.thumbs.Len(); looked > cells {
		t.Errorf("the sheet looked %d thumbnails up, want at most the %d cells in view", looked, cells)
	}
	w.press(xkb.KeyEnd, 0)
	if h.focused() != len(items)-1 {
		t.Errorf("End focused %d, want the last item", h.focused())
	}
}

func TestThumbnailsWithoutForgetImageAreRefused(t *testing.T) {
	th := thumbnail.New(thumbnail.Defaults(xdg.OS, browsertest.MIME(t)))
	defer func() {
		if recover() == nil {
			t.Error("Quick Look took Thumbnails without ForgetImage")
		}
	}()
	New(Deps{Windows: None, Thumbnails: th, Font: treetest.Font(t), Scale: func() float64 { return 1 }})
}

// The host tells the selection again at each change of its folder: the
// items the sheet shows already keep their cells and lookups.
func TestTheSheetKeepsTheCellsOfItemsThatStay(t *testing.T) {
	h := newHarness(t, options{})
	items := h.texts("a.txt", "b.txt", "c.txt")
	w := h.openSelection(items, 1)
	w.press('2', app.ModCtrl)
	cells := func() []widget.Widget {
		h.layOut()
		return slices.Clone(h.q.sheet.grid.Children())
	}
	was, lookups := cells(), h.q.sheet.thumbs
	owed := widget.DamageGeneration()
	h.q.ShowSelection(slices.Clone(items), 1)
	if !slices.Equal(cells(), was) || widget.DamageGeneration() != owed || h.focused() != 1 || h.q.sheet.thumbs != lookups {
		t.Errorf("the same selection makes the sheet again, at %d", h.focused())
	}
	h.q.ShowSelection([]Item{items[0], items[2]}, 1)
	if now := cells(); !slices.Equal(now, []widget.Widget{was[0], was[2]}) || h.focused() != 1 {
		t.Errorf("a selection of two of them shows %d cells made again, at %d", len(now), h.focused())
	}
}
