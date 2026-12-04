package preview

import (
	"image"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
)

// A box that leaves the pages as wide as they were keeps them drawn:
// they lay out as before, so the scroll's range does not move and
// nothing would draw them again. A box that narrows them draws them
// again at their new width.
func TestAFitThatKeepsThePagesWidthKeepsThemDrawn(t *testing.T) {
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "one.pdf"), longPDF(1)))
	if !f.v.PageDrawn(0) {
		t.Fatal("the page did not draw")
	}
	box, text, width := f.v.cfg.Image, f.v.cfg.Text, f.v.pages.width
	f.v.Fit(image.Pt(box.X+100, box.Y), text)
	f.settle(t)
	if f.v.pages.width != width || !f.v.PageDrawn(0) {
		t.Errorf("a box %d px wider with the page bound by its height shows it %d px wide drawn %v, want %d px wide and drawn", 100, f.v.pages.width, f.v.PageDrawn(0), width)
	}
	f.v.Fit(image.Pt(box.X, box.Y/2), text)
	f.settle(t)
	if f.v.pages.width >= width || !f.v.PageDrawn(0) {
		t.Errorf("a box half as tall shows the page %d px wide drawn %v, want narrower than %d px and drawn", f.v.pages.width, f.v.PageDrawn(0), width)
	}
	if got := f.v.pages.tile(0).Rect.Dx(); got != f.v.pages.width {
		t.Errorf("the narrowed page draws %d px wide, want its slot's %d", got, f.v.pages.width)
	}
}

// A document longer than the screens around the one showing draws
// exactly the pages within pagesAhead screens of the viewport, those
// past the edge of that reach staying paper, and lets the ones a scroll
// takes out of it go while it draws the ones it brings into it.
func TestOnlyThePagesNearTheViewportDraw(t *testing.T) {
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "long.pdf"), longPDF(8)))
	f.checkDrawnNear(t, "opened")
	f.scroller(t).SetOffset(0, f.v.pages.column.Bounds().H)
	f.settle(t)
	f.checkDrawnNear(t, "scrolled to the end")
	if f.v.PageDrawn(0) {
		t.Error("the first page stays drawn with the document scrolled to its end")
	}
}

// checkDrawnNear fails unless the pages drawn are those whose slot
// lies within pagesAhead screens of the scroll's viewport, at least one
// is drawn and at least one is too far away to be.
func (f *frameLook) checkDrawnNear(t *testing.T, when string) {
	t.Helper()
	view := f.v.pages.scroll.Bounds()
	top, bottom := view.Y-view.H*pagesAhead, view.Y+view.H*(1+pagesAhead)
	var near, far int
	for i, s := range f.v.pages.slots {
		b := s.Bounds()
		within := b.Y+b.H >= top && b.Y <= bottom
		if within {
			near++
		} else {
			far++
		}
		if f.v.PageDrawn(i) != within {
			t.Errorf("%s, page %d at %+v in a viewport %+v drawn %v, want %v", when, i+1, b, view, f.v.PageDrawn(i), within)
		}
	}
	if near == 0 || far == 0 {
		t.Errorf("%s, %d pages lie near the viewport %+v and %d far, want some of each", when, near, view, far)
	}
}
