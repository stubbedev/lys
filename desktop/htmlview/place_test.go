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
