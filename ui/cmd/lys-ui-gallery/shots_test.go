package main

import (
	"image"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/ui"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// swayFloatingMin is the least a floating window is under sway, which
// the shots are taken on (floating_minimum_size): it widens any less.
var swayFloatingMin = widget.Size{W: 75, H: 50}

// fits draws the demo as sway shows the window it is shot in, on an
// output with room around it, and holds it to that window as a shot does.
func fits(t *testing.T, env ui.Env, d demo) error {
	t.Helper()
	root, view, window := d.build(env)
	defer view.Close()
	shown := widget.Size{W: max(window.W, swayFloatingMin.W), H: max(window.H, swayFloatingMin.H)}
	root.Arrange(render.Rect{W: shown.W, H: shown.H})
	out := capture.Frame{Width: shown.W + 1, Height: shown.H + 1, Format: capture.FormatXRGB8888}
	out.Stride = render.Stride(out.Width)
	out.Data = make([]byte, out.Stride*out.Height)
	widget.PaintRoot(render.New(out.Data, out.Stride, shown.W, shown.H), root)
	img, err := out.Image()
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.contentWithin(img, stageColor(), image.Rect(0, 0, window.W, window.H))
	return err
}

func testEnv(t *testing.T) ui.Env {
	t.Helper()
	widget.LoadStylesheet(galleryCSS)
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	return ui.Env{Face: face, Size: 14}
}

// The docs site publishes a picture of every demo, and one demo that
// does not fit its window stops all of it.
func TestEveryDemoFitsTheWindowItIsShotIn(t *testing.T) {
	env := testEnv(t)
	for _, d := range (&gallery{env: env}).demos(func(galleryMsg) {}) {
		if err := fits(t, env, d); err != nil {
			t.Error(err)
		}
	}
}

func TestADemoWithoutAWidthOverflowsItsWindow(t *testing.T) {
	d := section("Transcript", ui.Column(ui.Expand(transcript{})).SizeRequest(0, 180).Classes(css.Card))
	if err := fits(t, testEnv(t), d); err == nil {
		t.Error("a view that takes what it is offered was given nothing and still fits")
	}
}
