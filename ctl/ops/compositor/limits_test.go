package compositor

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/lib/wmipc"
)

func TestNoActionReachesAWindowPastTheLimits(t *testing.T) {
	const anywhere = "the fake service: this can land on any window, and one that is not to be reached is open"
	for _, tc := range []struct {
		opstest.Case
		did []string
	}{
		{Verb: "dispatch", Args: `{"action":["closewindow 3"]}`, Fails: anywhere, Denied: opstest.Denied{op.App: {"foot"}}},
		{Verb: "dispatch", Args: `{"action":["closewindow 3"]}`, Want: "{}", Denied: opstest.Denied{op.App: {"absent"}}, did: []string{"closewindow 3"}},
		{Verb: "show-desktop", Args: `{"state":"on"}`, Want: "{}", Denied: opstest.Denied{op.App: {"foot"}}, did: []string{"showdesktop on"}},
		{Verb: "cast", Want: `{"kind":"none","window":0}`, Denied: opstest.Denied{op.App: {"foot"}}},
		{Verb: "cast", Want: `{"kind":"window","window":3}`, Denied: opstest.Denied{op.App: {"editor"}}},
	} {
		fake := &fakeCompositor{cast: wmipc.CastTarget{Kind: wmipc.CastWindow, Window: 3}}
		tc.Run(t, noun(clitest.Service[compositor](fake)))
		if !slices.Equal(fake.Actions, tc.did) {
			t.Errorf("%s %s ran %q, want %q", tc.Verb, tc.Args, fake.Actions, tc.did)
		}
	}
}

func TestTheEventsAreRefusedWithinLimits(t *testing.T) {
	l := limited{compositor: &fakeCompositor{}}
	for event, err := range l.State(t.Context(), nil) {
		if event != nil || op.KindOf(err) != op.Refused {
			t.Errorf("got %v, %v", event, err)
		}
	}
	for event, err := range l.Changes(t.Context(), nil) {
		if event != nil || op.KindOf(err) != op.Refused {
			t.Errorf("got %v, %v", event, err)
		}
	}
}
