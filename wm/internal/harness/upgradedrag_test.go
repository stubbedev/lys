package harness

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
)

func TestAnUpgradeIsRefusedWhileAWaylandClientDrags(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	a := join(t, h, "a")
	r := &inputRig{t: t, h: h, c: a.c, in: a.in, w: a.w}
	r.moveOn(0, 20, 50)
	a.seen(t, "the pointer over a", func() bool {
		return slices.ContainsFunc(a.in.Log, func(l string) bool { return l == "motion 20,50" || l == "enter a 20,50" })
	})
	h.button(true)
	a.seen(t, "the press", func() bool { return a.in.Press != 0 })
	dragged := a.c.DataSource(map[string]string{mediatype.Text: "dragged"})
	if err := errors.Join(
		dragged.Data.SetActions(cw.WlDataDeviceManagerDndActionCopy),
		a.cb.Device.StartDrag(dragged.Data, a.w.Surface, nil, a.in.Press),
		a.c.Display.Flush(),
	); err != nil {
		t.Fatal(err)
	}
	a.seen(t, "the origin loses the pointer", func() bool { return slices.Contains(a.in.Log, "leave a") })
	var blockers []string
	h.Do(func(*headless.Backend, *compositor.Compositor) error {
		blockers = h.compositor.UpgradeBlockers()
		return nil
	})
	if len(blockers) != 1 || !strings.Contains(blockers[0], "a drag is in progress") {
		t.Fatalf("blockers with a Wayland drag in flight %v, want the defined refusal", blockers)
	}
	h.button(false)
}
