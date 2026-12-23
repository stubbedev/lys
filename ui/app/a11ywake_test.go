package app

import (
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// quietIntervals is how long a test listens to what must stay quiet:
// several of the bridge's intervals.
const quietIntervals = 400 * time.Millisecond

func a11yWatch(t *testing.T) (marked func() bool) {
	t.Helper()
	changed, stop := widget.WatchA11y()
	t.Cleanup(stop)
	return func() bool {
		select {
		case <-changed:
			return true
		default:
			return false
		}
	}
}

// An application read by an assistive technology sleeps while nothing
// changes and has a change read out, with accessibility turned off and
// on again while it runs, and is woken by nothing while it is off.
func TestAccessibilityFollowsAnApplicationThatRuns(t *testing.T) {
	bus := dbustest.Start(t)
	reader := bus.Conn(t)
	if err := reader.AddMatchSignal(dbus.WithMatchInterface("org.a11y.atspi.Event.Object")); err != nil {
		t.Fatal(err)
	}
	heard := make(chan *dbus.Signal, 64)
	reader.Signal(heard)

	var wakes atomic.Int64
	a := &Application{anim: anim.NewClock(time.Now), sess: wlsession.Unconnected(), wake: func(time.Duration) { wakes.Add(1) }}
	label := widget.NewLabel(widget.TextFace{Font: testFace(t), Px: 14}, "before", 0)
	root := widget.NewBox(widget.Column, 0, 0).Append(label, false)
	widget.SizeWithin(root, widget.Size{W: 400, H: 300})
	root.Arrange(render.Rect{W: 400, H: 300})
	a.windows = []*hostWindow{{host: &fakeHost{w: 400, h: 300}, router: &widget.Router{Root: root}, anim: a.anim}}
	t.Cleanup(a.stopAccessibility)

	quiet := func(while string) {
		t.Helper()
		pumpFor(a, quietIntervals)
		for len(heard) > 0 {
			<-heard
		}
		wakes.Store(0)
		pumpFor(a, quietIntervals)
		if got := wakes.Load(); got != 0 || len(heard) != 0 {
			t.Errorf("%s: %d loop wakes and %d events with nothing changing, want none", while, got, len(heard))
		}
	}
	says := func(text string) {
		t.Helper()
		label.SetText(text)
		pumpUntil(t, a, func() bool {
			select {
			case sig := <-heard:
				return sig.Name == "org.a11y.atspi.Event.Object.PropertyChange" && fmt.Sprint(sig.Body[3]) == fmt.Sprint(dbus.MakeVariant(text))
			default:
				return false
			}
		})
	}
	opts := A11YOptions{Address: bus.Address, Name: fmt.Sprintf("org.a11y.atspi.lysui.wake.p%d", os.Getpid())}
	for _, text := range []string{"on", "on again"} {
		if err := serveResult(t, a, opts); err != nil {
			t.Fatal(err)
		}
		quiet("serving")
		says(text)
		quiet("after a change")

		a.followA11yStatus(false)
		stopped := false
		a.postA11y("wait for the bridge to stop", func() error { return nil }, func(error) { stopped = true })
		pumpUntil(t, a, func() bool { return stopped })
		wakes.Store(0)
		label.SetText("off")
		pumpFor(a, quietIntervals)
		if got := wakes.Load(); got != 0 || len(heard) != 0 {
			t.Errorf("turned off: a change made %d loop wakes and %d events, want none", got, len(heard))
		}
	}
}

func pumpFor(a *Application, d time.Duration) {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(time.Millisecond) {
		a.pump(time.Now())
	}
}

// What the application itself changes of what is read, a window's tree
// swapped, a toast over it, its windows gone, is marked.
func TestWindowTreesComingAndGoingAreMarked(t *testing.T) {
	a := &Application{anim: anim.NewClock(time.Now), sess: wlsession.Unconnected()}
	w := &hostWindow{host: &fakeHost{w: 400, h: 300}, router: &widget.Router{Root: &spyRoot{}}, anim: a.anim}
	a.windows = []*hostWindow{w}
	layer := &toastLayer{hw: w, root: w.router.Root, clock: a.anim, owe: func(render.Rect) {}}
	toast := widget.NewToast(testFace(t), "saved", time.Minute)
	marked := a11yWatch(t)
	for _, c := range []struct {
		name   string
		change func()
	}{
		{"a tree swapped", func() { w.setRoot(layer) }},
		{"a toast added", func() { layer.add(toast, dismissAtTimeout) }},
		{"a toast removed", func() { layer.remove(toast) }},
		{"the windows gone", func() { a.dropWindows() }},
	} {
		marked()
		c.change()
		if !marked() {
			t.Errorf("%s: nothing marked it", c.name)
		}
	}
	if roots := a.AppendRoots(nil); len(roots) != 0 {
		t.Errorf("%d roots with no window left", len(roots))
	}
}
