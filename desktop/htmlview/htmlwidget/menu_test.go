package htmlwidget

import (
	"log"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/htmlview/htmlviewtest"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/fontfiles"
	"github.com/stubbedev/lys/ui/widget"
)

type menuHost struct {
	menus  [][]widget.MenuItem
	copied []string
}

func (h *menuHost) OpenMenu(_ widget.Boundser, _ widget.TextFace, items []widget.MenuItem, _ widget.MenuOptions) {
	h.menus = append(h.menus, items)
}

func (h *menuHost) OpenPopover(widget.Boundser, widget.Widget, widget.PopoverOptions) func() {
	return func() {}
}

func (h *menuHost) Focus(widget.Widget) error { return nil }

func (h *menuHost) Clipboard() (widget.TextClipboard, bool) { return h, true }

func (h *menuHost) CopyText(s string) bool {
	h.copied = append(h.copied, s)
	return true
}

func (h *menuHost) PasteText(func(string)) {}

var originalColours = shelllocale.T("message-original-colours")

func (h *menuHost) HoldsText() bool { return false }

func TestARightClickOnTheBodyOpensItsMenu(t *testing.T) {
	files, err := fontfiles.Installed{}.Family(htmlviewtest.Family)
	if err != nil || len(files) == 0 {
		t.Fatalf("the test family: %v", err)
	}
	face, err := render.LoadFont(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var chosen []bool
	v := New(Config{Scale: func() float64 { return 1 }, OnLink: func(string) {}, OnAsWritten: func(on bool) { chosen = append(chosen, on) }, Invoke: func(func()) {}, Log: log.New(&logtest.Log{}, "", 0), Font: face})
	shown(t, v, wordsDoc, 400)
	h := &menuHost{}
	widget.SetSurfaceHost(v, h)
	p := routed(v)
	menu := func() map[string]widget.MenuItem {
		t.Helper()
		p.r.Press(evdev.BTNRight, widget.Point{X: wordX, Y: firstLine}, 0, p.at)
		if len(h.menus) == 0 {
			t.Fatal("a right click on the body opened no menu")
		}
		items := map[string]widget.MenuItem{}
		labels := []string{}
		for _, it := range h.menus[len(h.menus)-1] {
			items[it.Label], labels = it, append(labels, it.Label)
		}
		if !slices.Equal(labels, []string{widget.Tr("Copy"), widget.Tr("Select All"), "", originalColours}) {
			t.Fatalf("the body's menu is %v, want Copy, Select All and the original colours", labels)
		}
		return items
	}
	items := menu()
	if items[widget.Tr("Copy")].Enabled() || !items[widget.Tr("Select All")].Enabled() {
		t.Errorf("with nothing selected Copy is enabled %v and Select All %v, want false and true", items[widget.Tr("Copy")].Enabled(), items[widget.Tr("Select All")].Enabled())
	}
	p.clicks(widget.Point{X: wordX, Y: firstLine}, 2)
	items = menu()
	if !items[widget.Tr("Copy")].Enabled() {
		t.Fatal("with a word selected Copy is disabled")
	}
	items[widget.Tr("Copy")].OnClick()
	want, _ := v.SelectedText()
	if !slices.Equal(h.copied, []string{want}) {
		t.Errorf("Copy put %q on the clipboard, want the selection %q", h.copied, want)
	}
	items[widget.Tr("Select All")].OnClick()
	if all, _ := v.SelectedText(); len(all) <= len(want) {
		t.Errorf("Select All selected %q", all)
	}
	for _, on := range []bool{true, false} {
		row := menu()[originalColours]
		if row.Checked == on || row.Kind != widget.ItemCheck || !row.Enabled() {
			t.Fatalf("before choosing %v the row is %+v", on, row)
		}
		row.OnClick()
		if v.Document().AsWritten() != on {
			t.Errorf("the row leaves the document as written %v, want %v", v.Document().AsWritten(), on)
		}
	}
	if !slices.Equal(chosen, []bool{true, false}) {
		t.Errorf("the host hears %v", chosen)
	}
}
