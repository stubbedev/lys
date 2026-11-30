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
