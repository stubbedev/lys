package outputs

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/lib/wltest"
)

func TestAConfigurationOnAnEndedConnectionFailsWithItsReason(t *testing.T) {
	display := wltest.EndedDisplay(t)
	ctx := display.Context()
	ended := make(chan struct{})
	m := &Manager{ctx: ctx, display: display, manager: wlr.NewZwlrOutputManagerV1(ctx), ended: ended}
	reason := ctx.Err()
	m.dispatch()
	if err := m.Apply(nil); reason == nil || !errors.Is(err, reason) {
		t.Errorf("Apply = %v, want the failed request's %v", err, reason)
	}
}
