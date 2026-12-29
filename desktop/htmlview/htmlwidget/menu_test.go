package htmlwidget

import (
	"log"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/htmlview/htmlviewtest"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/htmlmark"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/fontfiles"
	"github.com/stubbedev/lys/ui/transfer"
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

func (h *menuHost) Holds([]string) bool { return false }

func (h *menuHost) CopyContent(transfer.Content) bool { return false }

func (h *menuHost) PasteContent(widget.ContentPaster) {}

func testFace(t *testing.T) *render.Typeface {
	t.Helper()
	faces, err := fontfiles.Installed{}.Family(htmlviewtest.Family)
	if err != nil || len(faces) == 0 {
		t.Fatalf("the test family: %v", err)
	}
	data, err := faces[0].Data()
	if err != nil {
		t.Fatal(err)
	}
	face, err := render.LoadFont(data)
	if err != nil {
		t.Fatal(err)
	}
	return face
}

func TestARightClickOnTheBodyOpensItsMenu(t *testing.T) {
	face := testFace(t)
	var chosen []htmlview.Reading
	v := New(Config{Scale: func() float64 { return 1 }, OnLink: func(string) {}, OnReading: func(r htmlview.Reading) { chosen = append(chosen, r) }, Invoke: func(func()) {}, Log: log.New(&logtest.Log{}, "", 0), Font: face})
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
		if v.Document().Reading().AsWritten != on {
			t.Errorf("the row leaves the document as written %v, want %v", v.Document().Reading().AsWritten, on)
		}
	}
	if !slices.Equal(chosen, []htmlview.Reading{{AsWritten: true}, {}}) {
		t.Errorf("the host hears %v", chosen)
	}
}

func TestThePlainTextOfADocumentIsSetInFixedWidthFromItsMenu(t *testing.T) {
	face := testFace(t)
	fixedWidth := shelllocale.T("message-fixed-width")
	for _, plain := range []bool{true, false} {
		mark := ""
		if plain {
			mark = htmlmark.Plain
		}
		v := New(Config{Scale: func() float64 { return 1 }, OnLink: func(string) {}, Invoke: func(func()) {}, Log: log.New(&logtest.Log{}, "", 0), Font: face})
		shown(t, v, `<div `+mark+`>text</div>`, 400)
		h := &menuHost{}
		widget.SetSurfaceHost(v, h)
		row := func() widget.MenuItem {
			v.OpenContextMenu(widget.Point{X: 1, Y: 1})
			rows := h.menus[len(h.menus)-1]
			return rows[len(rows)-1]
		}
		if !plain {
			if got := row().Label; got != originalColours {
				t.Errorf("a document of no plain text ends its menu with %q", got)
			}
			continue
		}
		v.ReadAs(htmlview.Reading{AsWritten: true})
		for _, on := range []bool{true, false} {
			if got := row(); got.Label != fixedWidth || got.Checked == on || got.Kind != widget.ItemCheck {
				t.Fatalf("before choosing %v the row is %+v", on, got)
			}
			row().OnClick()
			if want := (htmlview.Reading{AsWritten: true, FixedWidth: on}); v.Document().Reading() != want {
				t.Errorf("the document is read as %+v, want %+v", v.Document().Reading(), want)
			}
		}
	}
}
