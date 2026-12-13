package settings

import (
	"fmt"
	"image"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// searchShot is the results page of the last of queries, typed one
// after another and laid out after each, scrolled by scroll logical
// pixels, as the window at size paints it in device pixels.
func searchShot(t *testing.T, size treetest.ReportSize, scroll int, queries ...string) *image.NRGBA {
	t.Helper()
	k := testKit(t, "")
	cfg := k.store.svc.Config()
	w := newWindow(k, cfg, (&fakeAfter{}).after)
	w.stack.SetTransition(widget.StackNone, 0)
	apptheme.New(cfg).Attach(w.root)
	for _, query := range queries {
		searchFor(t, w.search, query)
		for range 3 {
			w.root.Arrange(render.Rect{W: size.W, H: size.H})
		}
	}
	if scroll != 0 {
		w.results.SetOffset(0, scroll)
		for range 3 {
			w.root.Arrange(render.Rect{W: size.W, H: size.H})
		}
	}
	dw, dh := size.W*size.Num/120, size.H*size.Num/120
	stride := render.Stride(dw)
	data := make([]byte, stride*dh)
	w.root.Paint(render.NewScaled(data, stride, dw, dh, render.DeviceScale{Num: size.Num, Denom: 120}))
	page := render.MapRect(w.results.Bounds(), render.DeviceScale{Num: size.Num, Denom: 120}).Intersect(render.Rect{W: dw, H: dh})
	return render.NRGBA(data[page.Y*stride+page.X*4:], stride, page.W, page.H)
}

// The results page paints as it always has: the setting rows of the
// hits on a card, at the top and scrolled into the list, at the owner's
// laptop size and at 1920x1080, whether its rows were bound to the hits
// at once or rebound to them from those of other queries.
func TestTheSearchResultsPaintAsSettingRowsOnACard(t *testing.T) {
	for _, size := range treetest.ReportSizes {
		for _, scroll := range []int{0, 900} {
			name := fmt.Sprintf("search-results-%dx%d-scroll%d", size.W*size.Num/120, size.H*size.Num/120, scroll)
			for _, queries := range [][]string{{"e"}, {"disp", "tearing", "e"}} {
				t.Run(fmt.Sprint(name, queries), func(t *testing.T) {
					golden.Check(t, filepath.Join("testdata", "golden"), name, searchShot(t, size, scroll, queries...), golden.Tolerance{})
				})
			}
		}
	}
}
