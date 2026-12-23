package portal

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/shell/service/idleinhibit"
)

func TestAnIdleHoldIsTheShellsUntilReleased(t *testing.T) {
	bus := dbustest.Start(t)
	hold := shellIdleHold(bus.Conn(t))
	if release, err := hold("org.app", "playing"); !errors.Is(err, dbusx.ErrNotRunning) || release != nil {
		t.Fatalf("without the shell: %v, want ErrNotRunning", err)
	}
	state := idleinhibit.NewState(fakeclock.New(), inhibitduration.Duration{})
	shellbustest.Serve(t, bus.Conn(t), idleinhibit.NewDaemon(state).Export)
	release, err := hold("org.app", "playing")
	if err != nil {
		t.Fatal(err)
	}
	if held := state.Status().Holds; len(held) != 1 || held[0].App != "org.app" || held[0].Reason != "playing" {
		t.Errorf("the shell holds %+v, want the app's", held)
	}
	release()
	if state.Inhibiting() {
		t.Error("the released hold still inhibits")
	}
}
