package htmlwidget

import (
	"image/color"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
)

const (
	perSecond = 120
	hold      = 100 * time.Millisecond
	playDoc   = `<body style="margin:0"><div style="height:30px"></div><img src="cid:a" style="display:block;margin-left:20px;width:40px;height:20px"><div style="height:2000px"></div>`
)

// playing is a page of playDoc in frames of its own, its GIF opened.
func playing(t *testing.T, h *host, mode treetest.DrawMode) (*Page, *treetest.Frames) {
	t.Helper()
	p := NewPage(newView(t, h, 1), 0)
	p.view.Show(prepareWith(t, playDoc, map[string][]byte{"cid:a": imagedecodetest.GIF(80, 40, 0, hold, red, color.RGBA{G: 0xff, A: 0xff}, blue)}, p.view.Viewport(paneW)))
	d := treetest.NewFrames(mode)
	treetest.Loop.Lock()
	t.Cleanup(treetest.Loop.Unlock)
	d.Start(t, p, paneW, paneH, 120, render.Color(0xff000000))
	d.Frame(t)
	(<-h.posted)()
	(<-h.posted)()
	return p, d
}

// run draws a second of frames, and is what of them painted: a frame of the
// GIF, whose next is then waited for, as a loop with time would have it.
func run(t *testing.T, h *host, d *treetest.Frames) (steps []render.Rect) {
	t.Helper()
	for range perSecond {
		f := d.Frame(t)
		if f.Painted == 0 {
			continue
		}
		steps = append(steps, render.UnionAll(f.Damage))
		(<-h.posted)()
	}
	return steps
}

func TestAMovingPictureRepaintsItsBoxOnceForEachFrameDue(t *testing.T) {
	for _, mode := range drawModes() {
		t.Run(mode.String(), func(t *testing.T) {
			h := posts()
			_, d := playing(t, h, mode)
			run(t, h, d)
			steps := run(t, h, d)
			if len(steps) < 9 || len(steps) > 10 {
				t.Errorf("a second of frames of %v painted %d times", hold, len(steps))
			}
			box := render.Rect{X: 20, Y: 30, W: 40, H: 20}
			for _, got := range steps {
				if got != box {
					t.Errorf("a step painted %+v, want the picture's box %+v", got, box)
				}
			}
			seen := map[color.RGBA]bool{}
			for range 3 {
				img := d.Shown(t, render.Rect{W: paneW, H: paneH})
				seen[img.RGBAAt(img.Rect.Min.X+40, img.Rect.Min.Y+40)] = true
				for d.Frame(t).Painted == 0 {
				}
				(<-h.posted)()
			}
			if len(seen) != 3 {
				t.Errorf("its three frames drew %v", seen)
			}
		})
	}
}

func TestAPictureScrolledAwayRestsUntilItIsBack(t *testing.T) {
	h := posts()
	p, d := playing(t, h, treetest.DrawRaster)
	run(t, h, d)
	p.SetOffset(0, 1000)
	d.Settle(t, 60)
	if steps := run(t, h, d); len(steps) != 0 {
		t.Errorf("scrolled away, the picture painted %v", steps)
	}
	if len(h.posted) != 0 {
		t.Error("scrolled away, its frames are decoded")
	}
	p.SetOffset(0, 0)
	if steps := run(t, h, d); len(steps) < 5 {
		t.Errorf("back in view it painted %d times in a second", len(steps))
	}
}

func TestAPictureStandsStillWhereMotionIsReduced(t *testing.T) {
	h := posts()
	p, d := playing(t, h, treetest.DrawRaster)
	run(t, h, d)
	d.SetMotion(anim.MotionReduced)
	d.Settle(t, perSecond)
	if steps := run(t, h, d); len(steps) != 0 {
		t.Errorf("with motion reduced, the picture painted %v", steps)
	}
	if len(p.view.playing) == 0 {
		t.Fatal("the picture never played")
	}
	for _, held := range p.view.playing {
		if held.Pending() {
			t.Error("with motion reduced, a frame is still waited for")
		}
	}
	if len(h.posted) != 0 {
		t.Error("with motion reduced, its frames are decoded")
	}
}

func TestAPictureOfTheDocumentShownBeforePlaysNoMore(t *testing.T) {
	h := posts()
	p, d := playing(t, h, treetest.DrawRaster)
	run(t, h, d)
	p.view.Show(prepare(t, linkDoc, p.view.Viewport(paneW)))
	if len(p.view.playing) != 0 {
		t.Errorf("%d pictures of the document before still play", len(p.view.playing))
	}
	d.Settle(t, 60)
	for range perSecond {
		if f := d.Frame(t); f.Painted != 0 {
			t.Fatalf("the document shown now is painted again: %v", f.Damage)
		}
	}
}
