package harness

import (
	"errors"
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/ipc"
	"github.com/stubbedev/lys/wm/internal/wm"
)

func TestAPressedTabIsShown(t *testing.T) {
	t.Parallel()
	background, shown := image.Pt(40, 5), image.Pt(120, 5)
	click := func(button uint32) func(*Harness, image.Point) {
		return func(h *Harness, at image.Point) { h.click(0, float64(at.X), float64(at.Y), button) }
	}
	tap := func(h *Harness, at image.Point) {
		h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
			o, touch := b.Outputs()[0], b.Touch()
			size := o.State().Mode.Size
			return errors.Join(
				touch.Down(1, o, float64(at.X)/float64(size.X), float64(at.Y)/float64(size.Y)), touch.Frame(),
				touch.Up(1), touch.Frame())
		})
	}
	cover := func(t *testing.T, h *Harness) {
		over := join(t, h, "cover")
		h.dispatch("togglefloating")
		for range 5 {
			h.dispatch("move left")
			h.dispatch("move up")
		}
		h.settled(over.c, "a window over the tabs", func(w wmipc.WindowDetails) bool {
			return w.Floating && background.In(ipc.RectangleOf(w.Rect))
		}, "cover")
	}
	for _, tc := range []struct {
		name    string
		arrange func(*testing.T, *Harness)
		press   func(*Harness, image.Point)
		at      image.Point
		focused string
	}{
		{name: "a click on the background tab", press: click(evdev.BTNLeft), at: background, focused: "a"},
		{name: "a tap on the background tab", press: tap, at: background, focused: "a"},
		{name: "a click on the shown tab", press: click(evdev.BTNLeft), at: shown, focused: "b"},
		{name: "a right click on the background tab", press: click(evdev.BTNRight), at: background, focused: "b"},
		{name: "a click on a window over the tab", arrange: cover, press: click(evdev.BTNLeft), at: background, focused: "cover"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := StartWith(t, func(cfg *compositor.Config) { cfg.WM.Focus.FollowsMouse = wm.FollowsMouseOff }, small)
			join(t, h, "a")
			h.dispatch("makegroup tab")
			join(t, h, "b")
			if tc.arrange != nil {
				tc.arrange(t, h)
			}
			want := h.idOf(tc.focused)
			tc.press(h, tc.at)
			h.Do(func(_ *headless.Backend, c *compositor.Compositor) error {
				if focused, _ := c.WM().Focused(); focused != want {
					t.Errorf("window %d focused, want %s's %d", focused, tc.focused, want)
				}
				return nil
			})
		})
	}
}
