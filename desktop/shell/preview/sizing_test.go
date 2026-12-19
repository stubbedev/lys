package preview

import (
	"image"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// A view that could never get a box to show in is refused as it is
// made: boxed without an image box, pages or not, and one that takes
// its boxes from Fit or its space but is given some. A view that gets
// its boxes, from its configuration, Fit or its space, is made. Controls
// need a title strip to show in.
func TestAViewWithNoWayToGetABoxIsRefused(t *testing.T) {
	h := newHarness(t)
	for name, edit := range map[string]func(*Config){
		"boxed pages without a box": func(c *Config) { c.Pages, c.Image, c.Text = true, image.Point{}, image.Point{} },
		"boxed without a box":       func(c *Config) { c.Image, c.Text = image.Point{}, image.Point{} },
		"boxed with a flat box":     func(c *Config) { c.Image = image.Pt(320, 0) },
		"filled given boxes":        func(c *Config) { c.Sizing, c.Pages = Filled, true },
		"fitted given boxes":        func(c *Config) { c.Sizing = Fitted },
		"controls without a strip":  func(c *Config) { c.Controls = []widget.Widget{widget.NewSpacer(1, 1)} },
	} {
		cfg := h.config()
		edit(&cfg)
		if v, err := New(cfg); err == nil || v != nil {
			t.Errorf("%s: made %v, %v, want it refused", name, v, err)
		}
	}
	for name, edit := range map[string]func(*Config){
		"boxed pages":  func(c *Config) { c.Pages = true },
		"filled pages": func(c *Config) { c.Sizing, c.Pages, c.Image, c.Text = Filled, true, image.Point{}, image.Point{} },
		"fitted pages": func(c *Config) { c.Sizing, c.Pages, c.Image, c.Text = Fitted, true, image.Point{}, image.Point{} },
		"titled with controls": func(c *Config) {
			c.Frame, c.Controls = Titled, []widget.Widget{widget.NewSpacer(1, 1)}
		},
	} {
		cfg := h.config()
		edit(&cfg)
		if _, err := New(cfg); err != nil {
			t.Errorf("%s: %v, want it made", name, err)
		}
	}
}

// filledPages is a Filled, unframed view of a document's pages through
// the test lys-docthumb, laid out w x h.
func filledPages(t *testing.T, h *harness) (*View, func(w, hgt int)) {
	t.Helper()
	h.src.Documents = dochelper.Opener(dochelpertest.Installed(t))
	v := h.view(func(c *Config) {
		c.Sizing, c.Frame, c.Pages, c.Image, c.Text = Filled, Unframed, true, image.Point{}, image.Point{}
	})
	return v, func(w, hgt int) { v.Root().Arrange(render.Rect{W: w, H: hgt}) }
}

// A Filled view waits for its space to load a document; a Paged one
// then keeps its pages, sized to the view's space: the first page fits
// whole, and no page is a pixel wide.
func TestAFilledViewFitsADocumentsPagesIntoItsSpace(t *testing.T) {
	h := newHarness(t)
	v, lay := filledPages(t, h)
	v.Show(writeFile(t, filepath.Join(t.TempDir(), "two.pdf"), longPDF(2)))
	h.drain()
	if h.started() != 0 {
		t.Fatalf("a view never laid out started %d loads, want none until it has its space", h.started())
	}
	lay(800, 600)
	h.until("the document's pages", func() bool {
		lay(800, 600)
		return v.Renderer() == Document
	})
	lay(800, 600)
	if v.pages.doc.info.Layout != dochelper.Paged || v.pages.width < 100 || v.pages.box != image.Pt(800, 600) {
		t.Errorf("the PDF lays out %v, %d px wide in a box %v, want pages in the view's 800x600", v.pages.doc.info.Layout, v.pages.width, v.pages.box)
	}
}
