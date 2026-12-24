package harness

import (
	"errors"
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/wm"
)

// rect is the window's floating rect.
func (h *Harness) rect(t *testing.T, title string) image.Rectangle {
	t.Helper()
	var rect image.Rectangle
	h.Do(func(_ *headless.Backend, c *compositor.Compositor) error {
		rect, _ = floatRect(c, title)
		return nil
	})
	return rect
}

// resize draws the window at size, as its client does when it picks a
// size of its own.
func resize(t *testing.T, c *testclient.Client, w *testclient.Window, size image.Point) {
	t.Helper()
	if err := errors.Join(
		w.Surface.Attach(c.Buffer(size, 0, fill(quickLookColor)), 0, 0),
		w.Surface.DamageBuffer(0, 0, int32(size.X), int32(size.Y)),
		w.Surface.Commit(), c.Display.Flush(),
	); err != nil {
		t.Fatal(err)
	}
}

// centred is a size extent placed around point.
func centred(at, size image.Point) image.Rectangle {
	return image.Rectangle{Min: at.Sub(size.Div(2)), Max: at.Add(size.Sub(size.Div(2)))}
}

// Quick Look takes the size its client draws at for every item it
// shows, around the centre the window had, and never past its output;
// another floating window keeps the size lys-wm gave it.
func TestQuickLookTakesTheSizeItsClientDrawsAroundItsCentre(t *testing.T) {
	t.Parallel()
	h := quickLookHarness(t, small)
	output := image.Rectangle{Max: small.Size}
	c := testclient.Connect(t, h.Socket())
	look := quickLook(c, "look")
	look.AwaitMapped("Quick Look to map")
	h.Eventually("Quick Look centred", floatingAt("look", wm.Centered(output, image.Pt(64, 64))))

	steps := []struct {
		item string
		size image.Point
	}{
		{"a wide picture", image.Pt(120, 50)},
		{"a tall picture", image.Pt(30, 80)},
		{"a page of text", image.Pt(80, 70)},
	}
	centre := image.Pt(80, 50)
	for i, step := range steps {
		if i == 1 {
			// The user drags the window by its title strip.
			was := h.rect(t, "look")
			mouseDrag(t, h)(evdev.BTNLeft, was.Min.Add(image.Pt(60, 25)), was.Min.Add(image.Pt(40, 15)))
			moved := was.Add(image.Pt(-20, -10))
			h.Eventually("the window where the drag left it", floatingAt("look", moved))
			centre = moved.Min.Add(moved.Size().Div(2))
		}
		resize(t, c, look, step.size)
		want := centred(centre, step.size)
		h.Eventually(step.item+"'s own frame around the same centre", floatingAt("look", want))
		if got := centreOf(h.rect(t, "look")); got != centre {
			t.Errorf("%s centred the window at %v, want %v", step.item, got, centre)
		}
	}

	resize(t, c, look, output.Size())
	h.Eventually("a frame of the whole output", floatingAt("look", output))

	// A floating window that is no Quick Look keeps the size lys-wm gave
	// it, whatever its client draws.
	app := c.Window("files", testclient.Fill(0, 0, 0xff))
	app.AwaitMapped("the file manager to map")
	dialog := c.Dialog(app, "dialog", fill(quickLookColor))
	dialog.AwaitMapped("the dialog to map")
	h.Eventually("the dialog floating, centred", floatingAt("dialog", image.Rect(48, 18, 112, 82)))
	resize(t, c, dialog, image.Pt(100, 50))
	h.Eventually("the dialog at the size lys-wm gave it", floatingAt("dialog", image.Rect(48, 18, 112, 82)))
}
