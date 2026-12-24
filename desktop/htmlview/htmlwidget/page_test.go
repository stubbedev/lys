package htmlwidget

import (
	"fmt"
	"image/color"
	"math"
	"testing"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

const paneW, paneH = 300, 200

// wideDoc reaches 700 px across a page paneW wide, drawn at its least zoom: a
// red box from its left edge, over a blue link that ends at its right one.
const wideDoc = `<body style="margin:0"><div style="width:1000px;height:100px;background:#f00"></div>` +
	`<a href="https://example.com/far" style="display:block;margin-left:900px;width:100px;height:900px;background:#00f"></a>`

const fittingDoc = `<body style="margin:0"><div style="height:900px;background:#f00"></div>`

func paged(t *testing.T, h *host, html string, measure int) *Page {
	t.Helper()
	p := NewPage(newView(t, h, 1), measure)
	p.Arrange(render.Rect{W: paneW, H: paneH})
	p.view.Show(prepare(t, html, p.Viewport()))
	p.Arrange(render.Rect{W: paneW, H: paneH})
	return p
}

func offsets(p *Page) [2]int {
	x, y := p.Offset()
	return [2]int{x, y}
}

func TestAPageReachesAcrossADocumentTooWideToReadWhole(t *testing.T) {
	h := &host{}
	p := paged(t, h, wideDoc, 0)
	if got := p.AxisRange(widget.Row); got.Page != paneW || got.Total != 700 {
		t.Fatalf("across, the page scrolls %+v, want the document's 700 px in %d", got, paneW)
	}
	p.SetOffset(400, 0)
	p.Arrange(p.Bounds())
	r := routed(p)
	for _, x := range []int{paneW - 5, 100} {
		r.click(widget.Point{X: x, Y: 150}, apart, 0)
	}
	if len(h.links) != 1 || h.links[0] != "https://example.com/far" {
		t.Errorf("clicks on the link at the document's right end and beside it opened %q, want the link once", h.links)
	}
}

func TestAPageOfADocumentThatFitsOnlyScrollsDown(t *testing.T) {
	p := paged(t, &host{}, fittingDoc, 0)
	if across, down := p.AxisRange(widget.Row), p.AxisRange(widget.Column); across.Overflows() || !down.Overflows() {
		t.Errorf("the page scrolls %+v across and %+v down, want down alone", across, down)
	}
}

func TestAPageFitsItsDocumentToTheRoomItsBoxLeaves(t *testing.T) {
	p := NewPage(newView(t, &host{}, 1), 0)
	p.AddClass("inset-page")
	p.AttachStylesheet(widget.NewStylesheet(".inset-page{padding:0 20px}", widget.StylePriorityTheme))
	pane := render.Rect{W: paneW, H: paneH}
	p.Arrange(pane)
	p.view.Show(prepare(t, fittingDoc, htmlview.Viewport{Width: paneW, DPR: 1}))
	for range 2 {
		p.Arrange(pane)
		if got := p.view.Document().Viewport().Width; got != paneW-40 {
			t.Errorf("the document is laid out %v px wide in the %d px left", got, paneW-40)
		}
		if got, want := p.view.Bounds(), (render.Rect{X: 20, W: paneW - 40, H: 900}); got != want {
			t.Errorf("the view stands at %+v, want %+v", got, want)
		}
	}
	wide := pane
	wide.W += 100
	p.Arrange(wide)
	if got := p.view.Bounds().W; got != wide.W-40 {
		t.Errorf("in a wider pane the view is %d px, want %d", got, wide.W-40)
	}
	p.RemoveClass("inset-page")
	p.Arrange(wide)
	if got, doc := p.view.Bounds().W, p.view.Document().Viewport().Width; got != wide.W || doc != float64(wide.W) {
		t.Errorf("without its padding the view is %d px and its document %v, want %d", got, doc, wide.W)
	}
}

func TestTheWheelTheFingersAndTheKeysMoveAPageBothWays(t *testing.T) {
	steps := map[string]struct {
		do       func(p *Page, r *widget.Router)
		sideways bool
	}{
		"the wheel":            {func(_ *Page, r *widget.Router) { r.Axis(0, 1, 0) }, false},
		"the wheel with shift": {func(_ *Page, r *widget.Router) { r.Axis(0, 1, widget.ModShift) }, true},
		"a tilted wheel":       {func(_ *Page, r *widget.Router) { r.Axis(1, 0, 0) }, true},
		"fingers down":         {func(_ *Page, r *widget.Router) { r.AxisPixels(0, 30, 0) }, false},
		"fingers across":       {func(_ *Page, r *widget.Router) { r.AxisPixels(30, 0, 0) }, true},
		"the right key":        {func(p *Page, _ *widget.Router) { p.view.KeyAction(widget.KeyRight, 0) }, true},
		"a drag past the side": {func(p *Page, _ *widget.Router) {
			p.view.PressAt(widget.Point{X: 10, Y: 100})
			p.view.DragMove(widget.Point{X: paneW + 30, Y: 100})
			p.view.PressEnd()
		}, true},
	}
	for name, step := range steps {
		t.Run(name, func(t *testing.T) {
			for html, wide := range map[string]bool{wideDoc: true, fittingDoc: false} {
				p := paged(t, &host{}, html, 0)
				r := &widget.Router{Root: p}
				r.Move(widget.Point{X: 50, Y: 100})
				step.do(p, r)
				got := offsets(p)
				if moved := got[0] > 0; moved != (step.sideways && wide) {
					t.Errorf("a document wider than the page %v: it moved %d px across", wide, got[0])
				}
				if !step.sideways && got[1] <= 0 {
					t.Errorf("a document wider than the page %v: it did not move down", wide)
				}
			}
		})
	}
}

func TestTheLeftKeyTakesAPageBack(t *testing.T) {
	p := paged(t, &host{}, wideDoc, 0)
	p.SetOffset(400, 0)
	p.view.KeyAction(widget.KeyLeft, 0)
	if got := offsets(p); got[0] >= 400 {
		t.Errorf("the left key left the page at %d px", got[0])
	}
}

func TestAFocusedLinkPastAPagesSideComesIntoView(t *testing.T) {
	p := paged(t, &host{}, wideDoc, 0)
	p.view.TrapTab(widget.FocusForward)
	if got := offsets(p); got[0] != 400 {
		t.Errorf("the link at the document's right end focused, the page stands at %d px across, want 400", got[0])
	}
}

func TestAPageFitsItsDocumentToAtMostItsMeasureInItsMiddle(t *testing.T) {
	for _, c := range []struct{ measure, width, x int }{{0, paneW, 0}, {200, 200, 50}, {400, paneW, 0}} {
		p := paged(t, &host{}, fittingDoc, c.measure)
		if got := p.view.Bounds(); got.W != c.width || got.X != c.x {
			t.Errorf("at a measure of %d the view lies at %+v, want %d px wide from %d", c.measure, got, c.width, c.x)
		}
		if got := p.view.Document().Viewport().Width; got != float64(c.width) {
			t.Errorf("at a measure of %d the document is laid out for %v px, want %d", c.measure, got, c.width)
		}
	}
	if got := NewPage(newView(t, &host{}, 1), 200).Viewport(); got.Width != 200 || got.LeastZoom != htmlview.ReadableZoom {
		t.Errorf("before a page is laid out its documents are for %+v, want its measure", got)
	}
}

// The room a page's own box takes comes out of what its document is fitted
// to, found out once.
func TestAPagesOwnBoxTakesFromItsDocumentsWidth(t *testing.T) {
	widget.LoadStylesheet(`.inset { padding: 0 20px; }`)
	t.Cleanup(func() { widget.LoadStylesheet("") })
	p := NewPage(newView(t, &host{}, 1), 0)
	p.AddClass("inset")
	p.Arrange(render.Rect{W: paneW, H: paneH})
	d := prepare(t, fittingDoc, p.Viewport())
	p.view.Show(d)
	for _, w := range []int{paneW, 400} {
		p.Arrange(render.Rect{W: w, H: paneH})
		if got := d.Viewport().Width; got != float64(w-40) {
			t.Errorf("in a pane of %d the document is laid out for %v px, want %d", w, got, w-40)
		}
		if p.AxisRange(widget.Row).Overflows() {
			t.Errorf("in a pane of %d the page scrolls %+v across", w, p.AxisRange(widget.Row))
		}
	}
}

func TestAPagePannedDrawsTheDocumentThere(t *testing.T) {
	for _, mode := range drawModes() {
		for _, num := range []int{120, 180} {
			t.Run(fmt.Sprintf("%v-%d", mode, num), func(t *testing.T) {
				p := NewPage(newView(t, &host{}, 1), 0)
				p.view.Show(prepare(t, wideDoc, p.view.Viewport(paneW)))
				d := treetest.NewFrames(mode)
				treetest.Loop.Lock()
				defer treetest.Loop.Unlock()
				d.Start(t, p, paneW, paneH, num, render.Color(0xff000000))
				d.Frame(t)
				d.Frame(t)
				at := func(x, y int) color.RGBA {
					img := d.Shown(t, render.Rect{W: paneW, H: paneH})
					return img.RGBAAt(img.Rect.Min.X+x*num/120, img.Rect.Min.Y+y*num/120)
				}
				if got := at(paneW-10, 150); got == blue {
					t.Fatal("the link past the page's side is drawn before the page pans")
				}
				for _, step := range []struct {
					offset, x, y int
					want         color.RGBA
				}{{150, 5, 10, red}, {400, paneW - 10, 150, blue}, {400, 5, 10, red}, {0, 5, 10, red}} {
					p.SetOffset(step.offset, 0)
					d.Frame(t)
					if got := at(step.x, step.y); got != step.want {
						t.Errorf("panned to %d, %d,%d reads %v, want %v", step.offset, step.x, step.y, got, step.want)
					}
				}
				d.CheckWhole(t)
			})
		}
	}
}

func TestAPageShowsAWideDocumentAtItsLeastZoom(t *testing.T) {
	p := paged(t, &host{}, wideDoc, 0)
	d := p.view.Document()
	if got := d.Width() / 1000; math.Abs(got-htmlview.ReadableZoom) > 1e-9 {
		t.Errorf("a document 1000 px wide shows at %v of its size, want %v", got, htmlview.ReadableZoom)
	}
}
