package viewer

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/viewer/internal/locale"
)

var window = widget.Size{W: 1200, H: 900}

func (h *harness) menuKey(v *Viewer, keys string) []widget.MenuItem {
	h.t.Helper()
	return menutest.Opened(h.t, v.Root(), func() {
		if !h.press(v, keys) {
			h.t.Fatalf("%s was not taken", keys)
		}
	})
}

func labels(ids ...string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		if id != "" {
			out[i] = locale.T().Get(id)
		}
	}
	return out
}

func enabled(t *testing.T, items []widget.MenuItem, want map[string]bool) {
	t.Helper()
	for id, on := range want {
		if got := menutest.Entry(t, items, locale.T().Get(id)).Enabled(); got != on {
			t.Errorf("%s is enabled %v, want %v", id, got, on)
		}
	}
}

func TestAPictureOpensItsMenuOnARightClickAndTheMenuKeys(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	pic := writeFile(t, filepath.Join(dir, "a.png"), pngData(t, 8, 8))
	writeFile(t, filepath.Join(dir, "b.png"), pngData(t, 8, 8))
	v := h.viewer()
	h.open(v, pic)
	want := labels("viewer-copy", "viewer-open-with", "", "viewer-zoom-in", "viewer-zoom-out", "viewer-zoom-fit", "viewer-zoom-actual", "", "viewer-loop", "", "viewer-previous", "viewer-next", "", "viewer-fullscreen", "", "viewer-trash")
	items := menutest.RightClick(t, v.Root(), v.View().Picture(), window)
	if got := menutest.Labels(items); !slices.Equal(got, want) {
		t.Fatalf("a right click on the picture opened %q, want %q", got, want)
	}
	clicked := v.View().Picture().Bounds()
	enabled(t, items, map[string]bool{
		"viewer-copy": true, "viewer-open-with": true, "viewer-zoom-in": true, "viewer-zoom-fit": true,
		"viewer-loop": false, "viewer-previous": false, "viewer-next": true, "viewer-trash": true,
	})
	if accel := menutest.Entry(t, items, locale.T().Get("viewer-zoom-in")).Accel; accel != mustAccel(zoomKeys[zoomIn][0]).String() {
		t.Errorf("Zoom In names %q, not its key", accel)
	}
	for _, k := range menuKeys {
		if got := menutest.Labels(h.menuKey(v, k)); !slices.Equal(got, want) {
			t.Errorf("%s opened %q, want %q", k, got, want)
		}
	}

	menutest.Choose(t, items, locale.T().Get("viewer-copy"))
	h.until("the picture copied", func() bool { return len(h.copied) == 1 })
	menutest.Choose(t, items, locale.T().Get("viewer-fullscreen"))
	if !slices.Equal(h.fullscreen, []bool{true}) || v.bar.Visible() || !menutest.Entry(t, items, locale.T().Get("viewer-fullscreen")).IsChecked() {
		t.Errorf("Full Screen asked %v with the toolbar shown %v", h.fullscreen, v.bar.Visible())
	}
	menutest.Choose(t, items, locale.T().Get("viewer-next"))
	h.landed(v)
	if current(t, v) != "b.png" || !v.previous.Enabled() {
		t.Errorf("Next showed %s, previous enabled %v", current(t, v), v.previous.Enabled())
	}
	menutest.Choose(t, items, locale.T().Get("viewer-open-with"))
	if !slices.Equal(h.openedWith, []string{filepath.Join(dir, "b.png")}) {
		t.Errorf("Open With asked for %q", h.openedWith)
	}
	if at, b := h.openedAt[0], clicked; at.X != b.X+b.W/2 || at.Y != b.Y+b.H/2 {
		t.Errorf("Open With chosen in full screen opened at %v, not where the menu opened on %v", at, b)
	}
	menutest.Choose(t, items, locale.T().Get("viewer-trash"))
	h.until("b.png trashed", func() bool { return len(h.toasts) == 2 })
	if current(t, v) != "a.png" {
		t.Errorf("Move to Trash left %s shown", current(t, v))
	}
}

func TestAVideoMenuLoopsAndDoesNotZoom(t *testing.T) {
	h := newHarness(t)
	v := h.viewer()
	h.open(v, writeFile(t, filepath.Join(t.TempDir(), "a.y4m"), y4mClip(64, 32, 4)))
	items := menutest.RightClick(t, v.Root(), v.canvas, window)
	enabled(t, items, map[string]bool{"viewer-loop": true, "viewer-copy": false, "viewer-zoom-in": false, "viewer-trash": true})
	menutest.Choose(t, items, locale.T().Get("viewer-loop"))
	if !v.View().Stream().Loop() || !v.loop.Active() {
		t.Error("Loop did not loop the video")
	}
}

func TestTheEmptyViewerOpensNoMenu(t *testing.T) {
	h := newHarness(t)
	v := h.viewer()
	v.Open(Files())
	if items := menutest.RightClick(t, v.Root(), v.canvas, window); items != nil {
		t.Errorf("a right click on the empty viewer opened %q", menutest.Labels(items))
	}
	if items := h.menuKey(v, menuKeys[0]); items != nil {
		t.Errorf("the Menu key on the empty viewer opened %q", menutest.Labels(items))
	}
}

func TestAMenuKeyTypedIntoAFieldIsTheFields(t *testing.T) {
	h, v := openDocument(t, "reading.pdf")
	h.settled(v)
	v.doc.typing = 1
	for _, k := range menuKeys {
		if h.press(v, k) {
			t.Errorf("%s was taken from the focused field", k)
		}
	}
}

func TestADocumentOpensItsMenuOnItsPage(t *testing.T) {
	h, v := openDocument(t, "reading.pdf")
	h.settled(v)
	d := v.doc
	want := labels("viewer-copy-text", "viewer-search", "viewer-outline", "", "viewer-previous-page", "viewer-next-page", "", "viewer-zoom-in", "viewer-zoom-out", "viewer-zoom-fit", "viewer-zoom-actual", "", "viewer-open-with", "", "viewer-previous", "viewer-next", "", "viewer-fullscreen", "", "viewer-trash")
	items := menutest.RightClick(t, v.Root(), d.area, window)
	if got := menutest.Labels(items); !slices.Equal(got, want) {
		t.Fatalf("a right click on the page opened %q, want %q", got, want)
	}
	enabled(t, items, map[string]bool{
		"viewer-copy-text": false, "viewer-search": true, "viewer-outline": true,
		"viewer-previous-page": false, "viewer-next-page": true, "viewer-zoom-in": true,
	})
	if got := menutest.Labels(h.menuKey(v, menuKeys[1])); !slices.Equal(got, want) {
		t.Errorf("%s opened %q, want %q", menuKeys[1], got, want)
	}

	r, from := h.pointerAt(v, d.text.Char(0).Box)
	_, to := h.pointerAt(v, d.text.Char(len("Reading")-1).Box)
	r.Move(from)
	r.Press(evdev.BTNLeft, from, 0, widget.NoInputTime)
	r.Move(to)
	r.Release(evdev.BTNLeft, to, widget.NoInputTime)
	menutest.Choose(t, items, locale.T().Get("viewer-copy-text"))
	if len(h.copied) != 1 {
		t.Fatalf("Copy copied %d things", len(h.copied))
	}
	if text, err := h.copied[0].Bytes(mediatype.UTF8Text); err != nil || string(text) != "Reading" {
		t.Errorf("Copy put %q, %v on the clipboard", text, err)
	}

	menutest.Choose(t, items, locale.T().Get("viewer-outline"))
	if !d.outline.Visible() || !d.outlineToggle.Active() {
		t.Error("Outline did not show the outline")
	}
	menutest.Choose(t, items, locale.T().Get("viewer-next-page"))
	h.settled(v)
	if d.page != 1 {
		t.Errorf("Next Page turned to page %d, want 2", d.page+1)
	}
	menutest.Choose(t, items, locale.T().Get("viewer-search"))
	if !d.searchBar.Visible() {
		t.Error("Find in Document did not open the search bar")
	}
}

func TestOpenWithOpensBesideWhatAskedForIt(t *testing.T) {
	h, v := openDocument(t, "reading.pdf")
	h.settled(v)
	items := menutest.RightClick(t, v.Root(), v.doc.area, window)
	menutest.Choose(t, items, locale.T().Get("viewer-open-with"))
	treetest.Button(t, v.Root(), locale.T().Get("viewer-open-with")).OnClick()
	b := v.doc.area.Bounds()
	want := []render.Rect{{X: b.X + b.W/2, Y: b.Y + b.H/2, W: 1, H: 1}, v.openWith.Bounds()}
	if !slices.Equal(h.openedAt, want) {
		t.Errorf("Open With from the document's menu and then the toolbar opened at %v, want %v", h.openedAt, want)
	}
}
