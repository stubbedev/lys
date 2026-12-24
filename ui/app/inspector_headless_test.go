package app_test

import (
	"fmt"
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wltest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/internal/headlesstest/inproc"
	"github.com/stubbedev/lys/ui/widget"
)

// The inspector's planes reach the screen over the surface they stand on,
// the panel in its top right corner and the overlay's outline along its
// edge, and leave it when it goes off, the surface itself repainting
// nothing for either.
func TestTheInspectorShowsOverItsSurface(t *testing.T) {
	wltest.Require(t)
	paints := make(chan struct{}, 64)
	var a *app.Application
	inproc.Show(t, func(application *app.Application, out *app.Output) error {
		a = application
		fill := widget.NewDrawingArea(100, 100)
		fill.OnDraw = func(cv *render.Canvas, r render.Rect) {
			cv.FillRect(r, gpuCover)
			paints <- struct{}{}
		}
		_, err := a.NewLayer(app.LayerConfig{
			Output:     out,
			Layer:      app.LayerOverlay,
			Anchor:     app.AnchorTop | app.AnchorBottom | app.AnchorLeft | app.AnchorRight,
			Namespace:  "lys-ui-inspector-test",
			Root:       fill,
			Background: gpuBackground,
		})
		return err
	})
	c := inproc.Capture(t)
	const inset = 12
	wantInspector := func(on bool) {
		t.Helper()
		wltest.Eventually(t, fmt.Sprintf("the inspector on screen: %v", on), func() error {
			f, err := c.CaptureOutput(c.Outputs()[0], capture.Options{})
			if err != nil {
				return err
			}
			img, err := f.Image()
			if err != nil {
				return err
			}
			b := img.Bounds()
			for name, at := range map[string]image.Point{"panel": {b.Max.X - inset, b.Min.Y + inset}, "outline": b.Min} {
				alone := inproc.WantColor(img, at.X, at.Y, gpuCover) == nil
				if alone == on {
					return fmt.Errorf("the %s at %v shows the surface alone: %v", name, at, alone)
				}
			}
			return nil
		})
	}
	wantInspector(false)
	painted := len(paints)
	a.Invoke(func() { a.SetInspect(true) })
	wantInspector(true)
	a.Invoke(func() { a.SetInspect(false) })
	wantInspector(false)
	if now := len(paints); now != painted {
		t.Errorf("the surface painted %d times more under the inspector", now-painted)
	}
}
