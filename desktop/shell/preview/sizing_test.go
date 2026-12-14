package preview

import (
	"fmt"
	"image"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/folio/html/mailtest"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
)

// A view that could never get a box to show in is refused as it is
// made: boxed without an image box, pages or not, and one that takes
// its boxes from Fit or its space but is given some. A view that gets
// its boxes, from its configuration, Fit or its space, is made.
func TestAViewWithNoWayToGetABoxIsRefused(t *testing.T) {
	h := newHarness(t)
	for name, edit := range map[string]func(*Config){
		"boxed pages without a box": func(c *Config) { c.Pages, c.Image, c.Text = true, image.Point{}, image.Point{} },
		"boxed without a box":       func(c *Config) { c.Image, c.Text = image.Point{}, image.Point{} },
		"boxed with a flat box":     func(c *Config) { c.Image = image.Pt(320, 0) },
		"filled given boxes":        func(c *Config) { c.Sizing, c.Pages = Filled, true },
		"fitted given boxes":        func(c *Config) { c.Sizing = Fitted },
		"pages at no scale":         func(c *Config) { c.Pages, c.Scale = true, nil },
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

// A Filled view waits for its space to load a document, then lays a
// message out as one column as wide as that space: its pages back to
// back, every one the column's width, and the first drawn. Given a
// narrower space it lays the message out again at that width.
func TestAFilledViewLaysAMessageOutAsOneColumnAsWideAsItsSpace(t *testing.T) {
	h := newHarness(t)
	v, lay := filledPages(t, h)
	path := writeFile(t, filepath.Join(t.TempDir(), "menu.eml"), mailtest.Sample(nil))
	v.Show(path)
	h.drain()
	if h.started() != 0 {
		t.Fatalf("a view never laid out started %d loads, want none until it has its space", h.started())
	}
	for _, width := range []int{700, 420} {
		lay(width, 600)
		h.until(fmt.Sprintf("the message laid out %d px wide", width), func() bool {
			lay(width, 600)
			return v.Renderer() == Document && v.pages.doc.column == width
		})
		if v.pages.doc.info.Layout != dochelper.Reflow {
			t.Fatalf("at %d px the message lays out as %v, want one column", width, v.pages.doc.info.Layout)
		}
		if v.pages.indicator.Visible() {
			t.Errorf("at %d px the column shows a page indicator", width)
		}
		h.until("the first stretch drawn", func() bool {
			lay(width, 600)
			v.pages.refresh()
			return v.PageDrawn(0)
		})
		var y int
		for i, s := range v.pages.slots {
			b := s.Bounds()
			if b.W != v.pages.width || b.W < width-32 || (i > 0 && b.Y != y) {
				t.Errorf("at %d px stretch %d lies at %+v, want %d px wide (about the space) right under the last, at %d", width, i+1, b, v.pages.width, y)
			}
			y = b.Y + b.H
		}
	}
}

// At scale 2 a Filled view lays a message's column out at half its
// space and draws it over the whole space, so its text reads at the
// desktop's size rather than at scale 1.
func TestAFilledViewLaysAMessageOutAtTheDesktopScale(t *testing.T) {
	h := newHarness(t)
	h.src.Documents = dochelper.Opener(dochelpertest.Installed(t))
	v := h.view(func(c *Config) {
		c.Sizing, c.Frame, c.Pages, c.Image, c.Text = Filled, Unframed, true, image.Point{}, image.Point{}
		c.Scale = func() float64 { return 2 }
	})
	lay := func() { v.Root().Arrange(render.Rect{W: 700, H: 600}) }
	v.Show(writeFile(t, filepath.Join(t.TempDir(), "menu.eml"), mailtest.Sample(nil)))
	h.until("the message laid out", func() bool {
		lay()
		return v.Renderer() == Document
	})
	if got := v.pages.doc.column; got != 350 {
		t.Fatalf("at scale 2 a 700 px space lays the column out %d wide, want 350", got)
	}
	if s := v.pages.slots[0].Bounds(); s.W < 700-32 {
		t.Errorf("at scale 2 the first stretch lies at %+v, want it over the space", s)
	}
}

// A Paged document in a Filled view keeps its pages, sized to the view's
// space: the first page fits whole, and no page is a pixel wide.
func TestAFilledViewFitsADocumentsPagesIntoItsSpace(t *testing.T) {
	h := newHarness(t)
	v, lay := filledPages(t, h)
	v.Show(writeFile(t, filepath.Join(t.TempDir(), "two.pdf"), longPDF(2)))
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
