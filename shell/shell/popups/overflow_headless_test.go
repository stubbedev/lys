package popups

import (
	"strconv"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/vinput"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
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
			h.p.svc.Receive(notifications.Request{AppName: "mail", Summary: "Mail " + strconv.Itoa(i), Body: "body of mail " + strconv.Itoa(i), Actions: []string{"default", "Open"}, ExpireTimeout: -1})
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

// headlessBar is the thickness, and the zone, of the bar the headless
// overflow test reserves the top of the output with.
const headlessBar = 30

// reserveTop maps a bar-like layer along the top of the output that
// reserves its thickness, as a panel does.
func (h *headlessStack) reserveTop() {
	h.t.Helper()
	if err := apptest.On(h.a, func() error {
		_, err := h.a.NewLayer(app.LayerConfig{
			Output: h.a.Session().Outputs()[0], Layer: app.LayerTop, Anchor: app.AnchorTop | app.AnchorLeft | app.AnchorRight,
			Height: headlessBar, ExclusiveZone: headlessBar, Root: widget.NewBox(widget.Column, 0, 0), Namespace: "lys-popups-test-bar",
		})
		return err
	}); err != nil {
		h.t.Fatal(err)
	}
}

// On a real compositor an unfolded stack taller than the output stays
// within what the output's exclusive zones leave of it, exactly: all of
// it bare, all but the zone beside a bar along the top. The card under
// the pointer stays in view, and the wheel
// over it, the pointer resting, scrolls its last card into view without
// folding it: down from a stack at the top, where older cards fan out
// below the front, up from one at the bottom, where they fan out above
// it. A finger scroll the other way moves it back (#886).
func TestHeadlessATallStackScrollsWithinItsOutput(t *testing.T) {
	for _, c := range []struct {
		position config.ScreenPosition
		zone     int
	}{{config.ScreenTopRight, 0}, {config.ScreenBottomRight, 0}, {config.ScreenTopRight, headlessBar}, {config.ScreenBottomRight, headlessBar}} {
		position := c.position
		t.Run(string(position)+"/zone-"+strconv.Itoa(c.zone), func(t *testing.T) {
			toward := 1
			if !popupAtTop(position) {
				toward = -1
			}
			h := openHeadlessStack(t, position)
			if c.zone > 0 {
				h.reserveTop()
			}
			h.grow(headlessTallStack)
			front := h.frontOnScreen()
			if toward > 0 {
				front.Y += c.zone
			}
			h.restAt(front, headlessSettleFrames)
			g := h.tall()
			if !g.hovered || !g.ex {
				t.Fatalf("the pointer on the front card left the stack folded: %+v", g)
			}
			if g.natural <= g.outputH {
				t.Fatalf("the unfolded stack is %dpx tall on a %dpx output: the test shows nothing", g.natural, g.outputH)
			}
			if limit := g.outputH - c.zone - g.marginsY; g.content.H != limit {
				t.Fatalf("the surface's content is %dpx tall on a %dpx output beside a %dpx zone, want %d", g.content.H, g.outputH, c.zone, limit)
			}
			if !g.frontShown {
				t.Errorf("the front card under the pointer left the surface as the stack unfolded: %+v", g)
			}
			if g.lastShown {
				t.Fatal("the last card shows before any scroll")
			}
			for range headlessWheelSteps {
				h.scrollFrame(func() error {
					return h.pointer.AxisDiscrete(vinput.SourceWheel, vinput.AxisVertical, float64(evdev.WheelAngle*toward), int32(toward))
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
