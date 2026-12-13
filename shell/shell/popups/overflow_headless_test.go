package popups

import (
	"strconv"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/vinput"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/internal/apptest"
)

// headlessTallStack is how many cards the headless overflow test
// stacks: unfolded, taller than sway's headless output.
const headlessTallStack = 10

// headlessWheelSteps bounds the wheel steps the last card may take to
// scroll into view.
const headlessWheelSteps = 120

// grow stacks cards of the stack's app up to n, the pointer away, and
// lets the surface settle at its new size.
func (h *headlessStack) grow(n int) {
	h.t.Helper()
	apptest.On(h.a, func() struct{} {
		h.p.cfg.Notification.PopupMaxVisible = uint32(n)
		for i := len(h.st.cards); i < n; i++ {
			h.p.svc.Notify("mail", 0, "", "Mail "+strconv.Itoa(i), "body of mail "+strconv.Itoa(i), []string{"default", "Open"}, -1)
		}
		h.p.sync()
		return struct{}{}
	})
	h.restAt(widget.Point{X: 1, Y: 1}, headlessSettleFrames)
}

// tallGeometry is the surface's content and the unfolded list's own
// height, and whether the stack's last card lies whole on the surface.
type tallGeometry struct {
	content     render.Rect
	natural     int
	lastShown   bool
	frontShown  bool
	lastY       int
	outputH     int
	marginsY    int
	hovered, ex bool
}

func (h *headlessStack) tall() tallGeometry {
	h.t.Helper()
	_, oh := h.pointer.OutputSize()
	return apptest.On(h.a, func() tallGeometry {
		host := h.p.host.Bounds()
		last := h.st.cards[len(h.st.cards)-1].swipe.Bounds()
		front := h.st.front().swipe.Bounds()
		m := popupMargins(h.p.cfg.Notification, float64(h.p.cfg.Styling.Scale))
		return tallGeometry{
			content:    host,
			natural:    widget.SizeWithin(h.p.list, widget.Size{W: host.W, H: 1 << 20}).H,
			lastShown:  last.Intersect(host) == last,
			frontShown: front.Intersect(host) == front,
			lastY:      last.Y,
			outputH:    int(oh),
			marginsY:   2 * int(m.Top+m.Bottom),
			hovered:    h.st.hovered,
			ex:         h.st.expanded(),
		}
	})
}

// scrollFrame sends one pointer axis event and waits for the frame
// that shows it.
func (h *headlessStack) scrollFrame(send func() error) {
	h.t.Helper()
	if err := send(); err != nil {
		h.t.Fatal(err)
	}
	if err := h.pointer.Roundtrip(); err != nil {
		h.t.Fatal(err)
	}
	surface := apptest.On(h.a, func() *app.LayerWindow { return h.p.win.(*app.LayerWindow) }).HostSurface()
	apptest.Drawn(h.t, h.a, surface, func() { h.p.host.Invalidate() })
}

// On a real compositor an unfolded stack taller than the output stays
// within the output, the card under the pointer in view, and the wheel
// over it, the pointer resting, scrolls its last card into view without
// folding it: down from a stack at the top, where older cards fan out
// below the front, up from one at the bottom, where they fan out above
// it. A finger scroll the other way moves it back (#886).
func TestHeadlessATallStackScrollsWithinItsOutput(t *testing.T) {
	for _, position := range []config.ScreenPosition{config.ScreenTopRight, config.ScreenBottomRight} {
		t.Run(string(position), func(t *testing.T) {
			toward := 1
			if !popupAtTop(position) {
				toward = -1
			}
			h := openHeadlessStack(t, position)
			h.grow(headlessTallStack)
			h.restAt(h.frontOnScreen(), headlessSettleFrames)
			g := h.tall()
			if !g.hovered || !g.ex {
				t.Fatalf("the pointer on the front card left the stack folded: %+v", g)
			}
			if g.natural <= g.outputH {
				t.Fatalf("the unfolded stack is %dpx tall on a %dpx output: the test shows nothing", g.natural, g.outputH)
			}
			if limit := g.outputH - g.marginsY; g.content.H > limit {
				t.Fatalf("the surface's content is %dpx tall on a %dpx output, want at most %d", g.content.H, g.outputH, limit)
			}
			if !g.frontShown {
				t.Errorf("the front card under the pointer left the surface as the stack unfolded: %+v", g)
			}
			if g.lastShown {
				t.Fatal("the last card shows before any scroll")
			}
			for range headlessWheelSteps {
				h.scrollFrame(func() error {
					return h.pointer.AxisDiscrete(vinput.SourceWheel, vinput.AxisVertical, float64(15*toward), int32(toward))
				})
				if g = h.tall(); g.lastShown || !g.ex {
					break
				}
			}
			if !g.ex || !g.hovered {
				t.Fatalf("scrolling folded the stack: %+v", g)
			}
			if !g.lastShown {
				t.Fatalf("the last card never scrolled into view: %+v", g)
			}
			before := g.lastY
			h.scrollFrame(func() error { return h.pointer.Axis(vinput.SourceFinger, vinput.AxisVertical, float64(-40*toward)) })
			h.scrollFrame(func() error { return h.pointer.AxisStop(vinput.SourceFinger, vinput.AxisVertical) })
			if g = h.tall(); (g.lastY-before)*toward <= 0 || !g.ex {
				t.Errorf("a finger scroll back left the last card at y %d from %d, the stack unfolded %v", g.lastY, before, g.ex)
			}
		})
	}
}
