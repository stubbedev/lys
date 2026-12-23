package calendar

import (
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestTheEventsOfACalendarPastTheLimitsAreNotThere(t *testing.T) {
	inUTC(t)
	fake := newFakeAgenda()
	for _, c := range []opstest.Case{
		{Verb: "list", Want: `[{"name":"Home","folder":"/cal/home"}]`},
		{Verb: "next", Want: `{"event":` + dentistJSON + `}`},
		{Verb: "show", Args: `{"event":"dentist"}`, Want: dentistJSON},
		{Verb: "show", Args: `{"event":"standup"}`, Fails: `the fake service: no event of the next 31 days is called "standup"`},
		{Verb: "join", Fails: "the fake service: no event of the next 31 days has a call"},
	} {
		c.Denied = opstest.Denied{op.Path: {"/cal/work"}}
		c.Run(t, noun(clitest.Service[agenda](fake)))
	}
	if len(fake.opened) > 0 {
		t.Errorf("opened %q", fake.opened)
	}
	var followed []Next
	for next := range (limited{agenda: fake, limits: func(op.Scope, string) bool { return false }}).Follow(t.Context()) {
		followed = append(followed, next)
	}
	if len(followed) != 1 || followed[0].Event != nil {
		t.Errorf("followed %+v", followed)
	}
}
