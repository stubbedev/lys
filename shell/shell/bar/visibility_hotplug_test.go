package bar

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/swaytest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/service/baripc"
	"github.com/stubbedev/lys/ui/app"
)

// An output plugged after startup, and one unplugged, reach Bar1's Outputs
// and are announced, on a real sway hotplugging headless outputs.
func TestBar1OutputsFollowHotplug(t *testing.T) {
	a := apptest.Run(t)
	bus := dbustest.Start(t)
	server := bus.Conn(t)
	daemon := baripc.NewDaemon(nil)
	shellbustest.Serve(t, server, daemon.Export)
	announced := make(chan []baripc.Output, 16)
	watch, err := baripc.NewClient(bus.Conn(t)).Follow(t.Context(), func(outputs []baripc.Output) { announced <- outputs }, func(err error) { t.Error(err) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watch.Stop() })
	requireAnnounced := func(want ...string) {
		t.Helper()
		var seen [][]baripc.Output
		for {
			got := waittest.For(t, announced, fmt.Sprintf("Bar1 to announce the outputs %q after it announced %v", want, seen))
			if slices.EqualFunc(got, want, func(o baripc.Output, name string) bool { return o == baripc.Output{Name: name} }) {
				return
			}
			seen = append(seen, got)
		}
	}

	o := &fakeOpener{}
	set := newSurfaceSet(o.open, noWallpaper)
	stop := apptest.On(a, func() func() {
		stop := set.followOutputs(a.Session(), showClock, func(*app.Output) {})
		set.publishTo(daemon.SetOutputs)
		return stop
	})
	t.Cleanup(func() { doOn(a, stop) })
	first := apptest.On(a, func() string { return a.Session().Outputs()[0].Name })
	requireAnnounced(first)
	swaytest.Msg(t, "create_output")
	requireAnnounced(first, "HEADLESS-2")
	swaytest.Msg(t, "output", "HEADLESS-2", "unplug")
	requireAnnounced(first)
	select {
	case outputs := <-announced:
		t.Errorf("an announcement past the unplug: %v", outputs)
	case <-time.After(quietWindow):
	}
}
