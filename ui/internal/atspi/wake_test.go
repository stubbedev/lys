package atspi

import (
	"net"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/ui/widget"
)

// timedScene is a scene whose bridge passes by itself, in a synctest
// bubble: it counts the loop's wakes and keeps each round of events.
type timedScene struct {
	*countingScene
	br     *Bridge
	label  *widget.Label
	start  time.Time
	events []event
	at     []time.Duration
}

// timed runs fn on the loop of a scene of one label, in a bubble, once
// the bridge's first pass is over.
func timed(t *testing.T, fn func(t *testing.T, s *timedScene)) {
	face := faceOf(t)
	synctest.Test(t, func(t *testing.T) {
		ours, theirs := net.Pipe()
		defer func() { _ = theirs.Close() }()
		conn, err := dbus.NewConn(ours)
		if err != nil {
			t.Fatal(err)
		}
		s := &timedScene{countingScene: newCountingScene(), start: time.Now()}
		s.label = widget.NewLabel(widget.TextFace{Font: face, Px: 13}, "before", render.RGB(0, 0, 0))
		root := widget.NewBox(widget.Column, 0, 0)
		root.Append(s.label, false)
		arrange(t, root, 300, 100)
		s.roots = []widget.Widget{root}
		s.br = newBridge(s, Options{emit: func(ev event) error {
			s.events = append(s.events, ev)
			s.at = append(s.at, time.Since(s.start))
			return nil
		}})
		s.br.conn, s.br.name = conn, "org.a11y.atspi.lysui.timed"
		go s.br.run()
		defer func() {
			s.br.Stop()
			s.drain()
		}()
		s.idle(time.Second)
		s.reset()
		fn(t, s)
	})
}

// idle is the loop with nothing to do but what the bridge asks, for d.
func (s *timedScene) idle(d time.Duration) {
	s.runUntil(closedAfter(d))
	synctest.Wait()
}

func closedAfter(d time.Duration) <-chan struct{} {
	c := make(chan struct{})
	time.AfterFunc(d, func() { close(c) })
	return c
}

func (s *timedScene) reset() {
	s.start = time.Now()
	s.invokes.Store(0)
	s.br.builds.Store(0)
	s.events, s.at = nil, nil
}

// rounds are the distinct times events went out at.
func (s *timedScene) rounds() []time.Duration { return slices.Compact(slices.Clone(s.at)) }

func (s *timedScene) names() []string {
	var out []string
	for _, ev := range s.events {
		out = append(out, ev.name[len("org.a11y.atspi.Event."):])
	}
	return out
}

func TestAnIdleSceneNeverWakesTheBridge(t *testing.T) {
	timed(t, func(t *testing.T, s *timedScene) {
		s.idle(time.Minute)
		if got := s.invokes.Load(); got != 0 || len(s.events) != 0 {
			t.Errorf("a minute of an unchanged scene woke the loop %d times and sent %v", got, s.names())
		}
	})
}

// One change is one pass and one round of events, within the interval,
// with the bounds the frame after it moved.
func TestOneChangeIsOneRoundOfEvents(t *testing.T) {
	timed(t, func(t *testing.T, s *timedScene) {
		s.label.SetText("after a while")
		s.idle(10 * time.Millisecond)
		arrange(t, s.roots[0], 400, 100)
		s.idle(time.Minute)
		if builds, invokes := s.br.builds.Load(), s.invokes.Load(); builds != 1 || invokes != 1 {
			t.Errorf("one change took %d passes and %d loop wakes, want one of each", builds, invokes)
		}
		rounds := s.rounds()
		if len(rounds) != 1 || rounds[0] > DefaultInterval {
			t.Fatalf("events went out at %v, want one round within %v", rounds, DefaultInterval)
		}
		for _, name := range []string{"Object.PropertyChange", "Object.TextChanged", "Object.BoundsChanged"} {
			if !slices.Contains(s.names(), name) {
				t.Errorf("the round %v lacks %s", s.names(), name)
			}
		}
	})
}

// A window that lays the change out late, its frames held back, has the
// bounds announced on their own and nothing lost.
func TestALateLayoutIsAnnouncedWhenItComes(t *testing.T) {
	timed(t, func(t *testing.T, s *timedScene) {
		s.label.SetText("after a while")
		s.idle(time.Second)
		s.reset()
		arrange(t, s.roots[0], 400, 100)
		s.idle(time.Second)
		if names := s.names(); len(s.rounds()) != 1 || !slices.Contains(names, "Object.BoundsChanged") {
			t.Errorf("a late layout announced %v at %v, want its bounds once", names, s.rounds())
		}
	})
}

// A change a frame, as an animation or typing makes, is announced at the
// interval, each round the latest state, and the last change is not lost.
func TestABurstIsAnnouncedAtTheInterval(t *testing.T) {
	timed(t, func(t *testing.T, s *timedScene) {
		const steps = 1000
		for i := range steps {
			s.label.SetText(strconv.Itoa(i))
			s.idle(time.Millisecond)
		}
		ended := time.Since(s.start)
		s.idle(time.Second)
		rounds := s.rounds()
		if most := int(ended/DefaultInterval) + 1; len(rounds) < 2 || len(rounds) > most {
			t.Errorf("%d rounds for %d changes over %v, want at most %d", len(rounds), steps, ended, most)
		}
		for i := 1; i < len(rounds); i++ {
			if gap := rounds[i] - rounds[i-1]; gap < DefaultInterval {
				t.Errorf("rounds %d and %d are %v apart, want %v at least", i-1, i, gap, DefaultInterval)
			}
		}
		if last := rounds[len(rounds)-1]; last > ended+DefaultInterval {
			t.Errorf("the last change, made by %v, went out at %v", ended, last)
		}
		if n := s.br.node(idOf(t, s.br, s.label)); n == nil || n.st.Text != strconv.Itoa(steps-1) {
			t.Errorf("published node %+v, want the last text", n)
		}
	})
}

// A focus that moves and then leaves with its widget reads in order: the
// new holder gains it, then loses it before the tree says it is gone.
func TestAFocusedWidgetRemovedIsAnnouncedInOrder(t *testing.T) {
	timed(t, func(t *testing.T, s *timedScene) {
		root := s.roots[0].(*widget.Box)
		button := widget.NewButton(widget.NewLabel(widget.TextFace{Font: faceOf(t), Px: 13}, "Delete", render.RGB(0, 0, 0)), 8, 4)
		root.Append(button, false)
		arrange(t, root, 300, 100)
		router := &widget.Router{Root: root}
		if err := router.SetFocus(button); err != nil {
			t.Fatal(err)
		}
		s.focus = button
		s.idle(time.Second)
		path := widgetPath(idOf(t, s.br, button))
		s.reset()
		root.Remove(button)
		router.Forget(button)
		s.focus = router.Focused()
		arrange(t, root, 300, 100)
		s.idle(time.Second)
		if len(s.rounds()) != 1 {
			t.Errorf("removing the focused widget took rounds at %v, want one", s.rounds())
		}
		lost := slices.IndexFunc(s.events, func(ev event) bool {
			return ev.path == path && ev.name == eventObject("StateChanged") && ev.args[0] == "focused" && ev.args[1] == int32(0)
		})
		gone := slices.IndexFunc(s.events, func(ev event) bool {
			return ev.name == eventObject("ChildrenChanged") && ev.args[0] == "remove"
		})
		if lost < 0 || gone < lost {
			t.Errorf("focus lost at event %d and the child gone at %d of %v, want the focus first", lost, gone, s.names())
		}
	})
}

// A change made while a slow bus still takes the last round's events is
// announced once it has, with no further change to prompt it.
func TestAChangeBehindASlowBusIsAnnounced(t *testing.T) {
	timed(t, func(t *testing.T, s *timedScene) {
		emit := s.br.emit
		s.br.emit = func(ev event) error {
			time.Sleep(time.Second)
			return emit(ev)
		}
		s.label.SetText("slow")
		s.idle(200 * time.Millisecond)
		s.label.SetText("behind")
		s.idle(time.Minute)
		if n := s.br.node(idOf(t, s.br, s.label)); n == nil || n.st.Text != "behind" {
			t.Errorf("published node %+v, want the change made behind the bus", n)
		}
		if got := s.br.builds.Load(); got != 2 {
			t.Errorf("%d passes for two changes, want two", got)
		}
	})
}

// A stopped bridge hears no more changes, and one stopped between a
// change and its pass takes none.
func TestAStoppedBridgeTakesNoPass(t *testing.T) {
	timed(t, func(t *testing.T, s *timedScene) {
		s.label.SetText("unheard")
		synctest.Wait()
		s.br.Stop()
		s.label.SetText("unheard too")
		s.idle(time.Minute)
		if got := s.br.builds.Load(); got != 0 || len(s.events) != 0 {
			t.Errorf("a stopped bridge took %d passes and sent %v", got, s.names())
		}
	})
}
