package outputs

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/lib/wltest"
)

func TestAConfigurationOnAnEndedConnectionFailsWithItsReason(t *testing.T) {
	ln := wltest.LoopbackDisplay(t, "wayland-outputs")
	t.Cleanup(func() { _ = ln.Close() })
	display, err := wl.Connect("")
	if err != nil {
		t.Fatal(err)
	}
	ctx := display.Context()
	ended := make(chan struct{})
	m := &Manager{ctx: ctx, display: display, manager: wlr.NewZwlrOutputManagerV1(ctx), ended: ended}
	ctx.SendRequest(display, 0, 3.5)
	reason := ctx.Err()
	m.dispatch()
	if err := m.Apply(nil); reason == nil || !errors.Is(err, reason) {
		t.Errorf("Apply = %v, want the failed request's %v", err, reason)
	}
}
