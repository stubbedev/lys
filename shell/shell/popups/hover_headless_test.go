package popups

import (
	"strconv"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/vinput"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/internal/notifytest"
	"github.com/stubbedev/lys/shell/service/notifications"
)

const headlessSettleFrames = 90

type headlessStack struct {
	t       *testing.T
	a       *app.Application
	p       *Popups
	st      *stack
	pointer *vinput.Device
	flips   int
}

func openHeadlessStack(t *testing.T, position config.ScreenPosition) *headlessStack {
	t.Helper()
	a := apptest.Run(t)
	svc := notifytest.NewService(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := config.Defaults()
	cfg.Notification.PopupPosition = position
	sheet := apptheme.New(cfg).Sheet
	pointer, err := vinput.Dial("", vinput.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pointer.Close)
	h := &headlessStack{t: t, a: a, pointer: pointer}
	h.moveTo(widget.Point{})
	apptest.On(a, func() struct{} {
		h.p = New(Deps{App: a, Notifications: svc, Config: cfg, Font: testFont(t), Sheet: sheet, Outputs: func() []*app.Output { return a.Session().Outputs() }, Spawner: spawn.New(), Now: time.Now, FileIcons: widgets.NewFileIcons(a.Invoke)})
		for i := range 3 {
			svc.Receive(notifications.Request{AppName: "mail", Summary: "Mail " + strconv.Itoa(i), Body: "body of mail " + strconv.Itoa(i), Actions: []string{"default", "Open"}, ExpireTimeout: -1})
		}
		h.p.sync()
		h.st = h.p.stacks[0]
		h.st.root.SetOnHoverWithin(func(on bool) {
			h.flips++
			h.p.hoverStack(h.st, on)
		})
		return struct{}{}
	})
	apptest.Until(t, a, "the popup surface to map", func() bool { return h.p.win != nil })
	return h
}

func (h *headlessStack) moveTo(at widget.Point) {
	h.t.Helper()
	ow, oh := h.pointer.OutputSize()
	if err := h.pointer.MotionAbsolute(intconv.Clamp[uint32](at.X), intconv.Clamp[uint32](at.Y), intconv.Clamp[uint32](ow), intconv.Clamp[uint32](oh)); err != nil {
		h.t.Fatal(err)
	}
	if err := h.pointer.Roundtrip(); err != nil {
		h.t.Fatal(err)
	}
}

func (h *headlessStack) frontOnScreen() widget.Point {
	h.t.Helper()
	ow, oh := h.pointer.OutputSize()
	return apptest.On(h.a, func() widget.Point {
		cfg := h.p.cfg.Notification
		m := popupMargins(cfg, float64(h.p.cfg.Styling.Scale))
		host, at := h.p.host.Bounds(), point(h.st.front().Summary)
		x := at.X + int(ow) - int(m.Right) - (host.X + host.W)
		y := at.Y + int(m.Top) - host.Y
		if _, v := widgets.Placement(cfg.PopupPosition); v == widget.AlignEnd {
			y = at.Y + int(oh) - int(m.Bottom) - (host.Y + host.H)
		}
		return widget.Point{X: x, Y: y}
	})
}

func (h *headlessStack) restAt(at widget.Point, frames int) {
	h.t.Helper()
	surface := apptest.On(h.a, func() *app.LayerWindow { return h.p.win.(*app.LayerWindow) }).HostSurface()
	for i := range frames {
		h.moveTo(widget.Point{X: at.X + i%2, Y: at.Y})
		apptest.Drawn(h.t, h.a, surface, func() { h.p.host.Invalidate() })
	}
}

type stackState struct {
	flips             int
	hovered, expanded bool
}

func (h *headlessStack) state() stackState {
	return apptest.On(h.a, func() stackState { return stackState{h.flips, h.st.hovered, h.st.expanded()} })
}

func TestHeadlessHoveringAnArrivingStackUnfoldsItOnce(t *testing.T) {
	for _, position := range []config.ScreenPosition{config.ScreenBottomRight, config.ScreenTopRight} {
		t.Run(string(position), func(t *testing.T) {
			h := openHeadlessStack(t, position)
			front := h.frontOnScreen()
			h.restAt(front, headlessSettleFrames)
			if got := h.state(); got != (stackState{1, true, true}) {
				t.Fatalf("a pointer resting on the stack from its arrival: %+v, want it unfolded once and settled", got)
			}

			h.restAt(widget.Point{X: 1, Y: 1}, headlessSettleFrames)
			if got := h.state(); got != (stackState{2, false, false}) {
				t.Fatalf("the pointer gone: %+v, want it folded once", got)
			}
			h.restAt(h.frontOnScreen(), headlessSettleFrames)
			if got := h.state(); got != (stackState{3, true, true}) {
				t.Errorf("the pointer back: %+v, want it unfolded once more and settled", got)
			}
		})
	}
}
