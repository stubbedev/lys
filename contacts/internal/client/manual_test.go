package client

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
)

// drawing is a picture of somebody before a wall.
func drawing(t *testing.T, w, h int, over, under color.NRGBA) []byte {
	t.Helper()
	const samples = 4
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(over), image.Point{}, draw.Src)
	within := func(x, y, cx, cy, r float64) bool { return (x-cx)*(x-cx)+(y-cy)*(y-cy) < r*r }
	for y := range h {
		for x := range w {
			var covered int
			for i := range samples * samples {
				px := (float64(x) + (float64(i%samples)+0.5)/samples) / float64(w)
				py := (float64(y) + (float64(i/samples)+0.5)/samples) / float64(h)
				if within(px, py, 0.5, 0.4, 0.18) || within(px, py, 0.5, 1.04, 0.38) {
					covered++
				}
			}
			mixed := func(a, b uint8) uint8 {
				return uint8((int(a)*(samples*samples-covered) + int(b)*covered) / (samples * samples))
			}
			img.SetNRGBA(x, y, color.NRGBA{mixed(over.R, under.R), mixed(over.G, under.G), mixed(over.B, under.B), 0xff})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestTheManualShowsTheWindow(t *testing.T) {
	treetest.BundledIcons(t)
	windowtest.ForTheManual(t, func(t *testing.T, name func(string) string, style func(*config.StylingConfig)) {
		hs := newHarness(t, village(t, drawing), setup{style: style, faces: treetest.ShippedFaces(t), around: noras()})
		win := hs.StillFrames(hs.c.Root(), windowWidth, windowHeight)
		win.SetScale(windowtest.ManualScale)
		hs.opens(nora)
		win.Draw()
		win.Within("the window", hs.c.Root())
		win.Shot(nil, name("contacts"))
	})
}
