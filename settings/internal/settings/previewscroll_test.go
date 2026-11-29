package settings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/widget"
)

const livePreviewClass = "settings-live-preview"

// livePreviewPages are the pages that embed a live preview, lys-shell's
// or lys-login's views drawn from the config the window edits.
func livePreviewPages(t *testing.T, win *window) []string {
	t.Helper()
	var ids []string
	for _, sec := range win.sections {
		for _, p := range sec.pages {
			win.show(p.id)
			if len(treetest.WithClass(win.page, livePreviewClass)) > 0 {
				ids = append(ids, p.id)
			}
		}
	}
	if len(ids) == 0 {
		t.Fatal("no page embeds a live preview")
	}
	return ids
}

// wheelThrough scrolls the open page from its top to its end a wheel
// step a frame, returning the frames of the steps that moved it.
func wheelThrough(t *testing.T, d *frames, win *window) []frameStat {
	t.Helper()
	win.page.SetOffset(0, 0)
	settle(t, d)
	var moved []frameStat
	for {
		_, before := win.page.Offset()
		wheelStep(win.page.Scroll)
		if _, after := win.page.Offset(); after == before {
			return moved
		}
		moved = append(moved, d.frame(t))
	}
}

// blankPreviews empties every live preview on the open page, each
// keeping the size it was laid out at: the page as it lays out with
// its previews, with nothing drawn in them.
func blankPreviews(t *testing.T, win *window) {
	t.Helper()
	for _, p := range treetest.WithClass(win.page, livePreviewClass) {
		b := p.(widget.Boundser).Bounds()
		p.(interface{ SetSizeRequest(w, h int) }).SetSizeRequest(b.W, b.H)
		for _, k := range p.(interface{ Children() []widget.Widget }).Children() {
			k.(interface{ SetVisible(bool) }).SetVisible(false)
		}
	}
}

// TestAWheelStepOverALivePreviewCostsWhatOneOverItsSpaceDoes is the
// gate of #517 on every page that embeds a live preview, in the window
// as lys-ui hosts it: once the page was scrolled through, each wheel
// step through it copies its view and paints exactly what the same step
// paints with the previews left blank at their size, so neither drawing
// a preview nor a layout motion inside one (lys-login's card springing
// after the page) costs a step anything. It counts work, never time.
func TestAWheelStepOverALivePreviewCostsWhatOneOverItsSpaceDoes(t *testing.T) {
	d, win := frameWindow(t, treetest.DrawRecorded, gateSize(), "launcher")
	for _, page := range livePreviewPages(t, win) {
		t.Run(page, func(t *testing.T) {
			win.navigate(page)
			settle(t, d)
			wheelThrough(t, d, win)
			shown := wheelThrough(t, d, win)
			blankPreviews(t, win)
			blank := wheelThrough(t, d, win)
			if len(shown) != len(blank) {
				t.Fatalf("%d wheel steps with its previews and %d with them blank, want the page laid out alike", len(shown), len(blank))
			}
			for i, f := range shown {
				if f.Copied != blank[i].Copied {
					t.Errorf("step %d copied %d of %d moves with its previews, %d blank", i, f.Copied, f.Moves, blank[i].Copied)
				}
				if f.Painted > blank[i].Painted {
					t.Errorf("step %d paints %d device px with its previews, want what it paints with them blank, %d", i, f.Painted, blank[i].Painted)
				}
			}
		})
	}
}
