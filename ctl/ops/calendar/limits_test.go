package calendar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestTheEventsOfACalendarPastTheLimitsAreNotThere(t *testing.T) {
	inUTC(t)
	fake := newFakeAgenda()
	noStandup := `the fake service: no event of the next 31 days is called "standup"`
	for _, c := range []opstest.Case{
		{Verb: "list", Want: `[` + homeJSON + `]`},
		{Verb: "next", Want: `{"event":` + dentistJSON + `}`},
		{Verb: "search", Args: `{"words":["a"]}`, Want: `[` + dentistJSON + `]`},
		{Verb: "show", Args: `{"event":"dentist"}`, Want: dentistJSON},
		{Verb: "show", Args: `{"event":"standup"}`, Fails: noStandup},
		{Verb: "delete", Args: `{"event":"standup"}`, Fails: noStandup},
		{Verb: "answer", Args: `{"event":"standup","reply":"accept"}`, Fails: noStandup},
		{Verb: "remove", Args: `{"calendar":"work"}`, Fails: `the fake service: no calendar is called "work"`},
		{Verb: "new", Args: `{"words":["a"],"calendar":"work"}`, Fails: `the fake service: no calendar is called "work"`},
		{Verb: "join", Fails: "the fake service: no event of the next 31 days has a call"},
	} {
		c.Denied = opstest.Denied{op.Account: {"ann"}}
		c.Run(t, noun(clitest.Service[agenda](fake)))
	}
	if len(fake.opened) > 0 || !slices.Equal(fake.did, []string{"search a"}) {
		t.Errorf("opened %q and did %q", fake.opened, fake.did)
	}
}

func TestACalendarPastTheLimitsIsNotAdded(t *testing.T) {
	none := limited{agenda: newFakeAgenda(), limits: func(op.Scope, string) bool { return false }}
	for _, p := range []addParams{{Name: "a", Folder: "/cal/a"}, {Name: "a", Account: "ann"}} {
		n, err := p.calendar()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := none.AddCalendar(t.Context(), n); err == nil {
			t.Errorf("%+v was added", n)
		}
	}
}

func TestAnEventPastTheLimitsIsNotFollowed(t *testing.T) {
	var followed []Next
	for next := range (limited{agenda: newFakeAgenda(), limits: func(op.Scope, string) bool { return false }}).Follow(t.Context()) {
		followed = append(followed, next)
	}
	if len(followed) != 1 || followed[0].Event != nil {
		t.Errorf("followed %+v", followed)
	}
}
