package htmlview

import (
	"fmt"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/lib/gputest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/shell/treetest"
)

// drawModes are the ways lys-ui draws a frame: on the CPU, recorded and
// played on the CPU, and with Vulkan when LYS_TEST_GPU names a device.
func drawModes() []treetest.DrawMode {
	if gputest.Enabled() {
		return []treetest.DrawMode{treetest.DrawRaster, treetest.DrawRecorded, treetest.DrawGPU}
	}
	return []treetest.DrawMode{treetest.DrawRaster, treetest.DrawRecorded}
}

// A view right of other widgets draws its document where the view lies,
// whichever way the frame is drawn and at any device scale.
func TestAViewDrawsItsDocumentWhereItLies(t *testing.T) {
	const gutter, width = 120, 300
	for _, mode := range drawModes() {
		for _, num := range []int{120, 180, 240} {
			t.Run(fmt.Sprintf("%v-%d", mode, num), func(t *testing.T) {
				v := newView(t, &host{}, 1)
				row := widget.NewBox(widget.Row, 0, 0)
				row.Append(widget.NewSpacer(gutter, 1), false)
				row.Append(v, true)
				v.Show(prepare(t, `<body style="margin:0"><div style="height:40px;width:20px;background:#f00"></div>`, nil, v.Viewport(width-gutter)))
				d := treetest.NewFrames(mode)
				treetest.Loop.Lock()
				defer treetest.Loop.Unlock()
				d.Start(t, row, width, 200, num, render.Color(0xff000000))
				d.Frame(t)
				d.Frame(t)
				b := v.Bounds()
				if b.X != gutter {
					t.Fatalf("the view lies at %+v, want it right of the %d px gutter", b, gutter)
				}
				img := d.Shown(t, render.Rect{W: width, H: 200})
				at := func(x, y int) color.RGBA {
					dx, dy := x*num/120, y*num/120
					return img.RGBAAt(img.Rect.Min.X+dx, img.Rect.Min.Y+dy)
				}
				if got := at(gutter+5, 10); got != red {
					t.Errorf("inside the document's red box, %d px into the view, reads %v", 5, got)
				}
				if got := at(gutter+30, 10); got != (color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}) {
					t.Errorf("right of the red box reads %v, want the white paper", got)
				}
				if got := at(gutter-5, 10); got == red || got.R == 0xff && got.G == 0xff {
					t.Errorf("left of the view reads %v, want neither the box nor the paper", got)
				}
			})
		}
	}
}

// A short document in a scroll that fills its height lays its paper over
// the whole viewport, and keeps it there as the viewport grows past a
// tile and shrinks back, leaving nothing to scroll while it fits.
func TestAShortDocumentsPaperFillsTheViewportAsItGrowsAndShrinks(t *testing.T) {
	const width, short, tall, back = 300, 200, 2400, 150
	window := render.Color(0xff000000)
	for _, mode := range drawModes() {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			v := newView(t, &host{}, 1)
			page := widget.NewScroll(v)
			page.VerticalOnly, page.FillY = true, true
			v.Show(prepare(t, `<body style="margin:0"><div style="height:40px;width:20px;background:#f00"></div>`, nil, v.Viewport(width)))
			d := treetest.NewFrames(mode)
			treetest.Loop.Lock()
			defer treetest.Loop.Unlock()
			d.Start(t, page, width, short, 120, window)
			d.Frame(t)
			d.Frame(t)
			paper := d.Shown(t, render.Rect{W: width, H: short}).RGBAAt(5, 60)
			if paper == red || paper == (color.RGBA{A: 0xff}) {
				t.Fatalf("below the red box reads %v, want the paper", paper)
			}
			for _, h := range []int{tall, back} {
				d.Resize(width, h)
				d.Frame(t)
				d.Frame(t)
				img := d.Shown(t, render.Rect{W: width, H: h})
				for _, y := range []int{h / 2, h - 1} {
					if got := img.RGBAAt(img.Rect.Min.X+5, img.Rect.Min.Y+y); got != paper {
						t.Errorf("%d px tall, row %d reads %v, want the paper %v", h, y, got, paper)
					}
				}
				if r := page.AxisRange(widget.Column); r.Overflows() {
					t.Errorf("%d px tall, the page scrolls %+v over a document that fits", h, r)
				}
				if got := v.Bounds().H; got != h {
					t.Errorf("%d px tall, the view is %d tall", h, got)
				}
			}
		})
	}
}
