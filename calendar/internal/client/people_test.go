package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const bea = "bea@example.org"

func TestAnInvitationIsAnsweredInItsPopover(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	e := hs.edit(t, october(20), "Interview: Alan")
	hs.run(func() {
		if labels := treetest.Labels(e); !slices.Contains(labels, "\u2068Grace Hopper\u2069 invites you") {
			t.Errorf("nobody asks: %q", labels)
		}
		if !treetest.Button(t, e, "Accept").HasClass(css.SuggestedAction) {
			t.Error("without an answer none leads")
		}
	})
	hs.press(t, e, "Maybe")
	if got := f.called("Answer"); !slices.Equal(got, []string{"Answer all TENTATIVE"}) {
		t.Errorf("answered %q", got)
	}
	hs.run(func() {
		if !treetest.Button(t, e, "Maybe").HasClass("selected") || treetest.Button(t, e, "Accept").HasClass(css.SuggestedAction) {
			t.Error("the answer given does not stand out")
		}
	})
	hs.press(t, e, "Decline")
	if got := hs.find(t, october(20), "Interview: Alan").State; got != widget.EventDeclined {
		t.Errorf("it shows as %v", got)
	}
	hs.do(hs.said().do)
	if got := hs.find(t, october(20), "Interview: Alan").State; got != widget.EventTentative {
		t.Errorf("undone it shows as %v", got)
	}
}

func TestWhoAsksAndWhoComesAreCalledAsTheContactsDo(t *testing.T) {
	f := aWeek(t)
	f.contacts.Hold([]contactsapi.Recipient{
		{Name: "The Admiral", To: []contactsapi.Mailbox{{Address: "grace@example.org"}}}, {Name: "Beatrice", To: []contactsapi.Mailbox{{Address: bea}}},
	}, nil)
	for i, d := range f.events {
		if d.Event.Summary == "Interview: Alan" {
			f.events[i].Event.Guests = []calendarapi.Guest{invited(calendarapi.Person{Name: "B", Address: bea})}
		}
	}
	hs := newHarness(t, f).start()
	e := hs.edit(t, october(20), "Interview: Alan")
	hs.run(func() {
		if labels := treetest.Labels(e); !slices.Contains(labels, "\u2068The Admiral\u2069 invites you") || !slices.Contains(labels, "Beatrice") {
			t.Errorf("they are called %q", labels)
		}
	})
}

func TestAnAnswerThatDoesNotGoThroughIsNotGiven(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	e := hs.edit(t, october(20), "Interview: Alan")
	f.refuse("Answer", errDown)
	hs.press(t, e, "Accept")
	hs.run(func() {
		if e.was.Answer != ical.AnswerNeeded || treetest.Button(t, e, "Accept").HasClass("selected") {
			t.Errorf("it says %q", e.was.Answer)
		}
	})
	f.refuse("Answer", nil)
	hs.do(hs.said().do)
	if got := hs.find(t, october(20), "Interview: Alan").State; got != widget.EventConfirmed {
		t.Errorf("tried again it shows as %v", got)
	}
}

func TestAnAnswerToASeriesAsksInPlaceToWhichTimes(t *testing.T) {
	f := aWeek(t)
	f.daily(teamCalendar, "Sync", []int{21, 22}, 16, 0, 30, answered(ical.AnswerNeeded))
	hs := newHarness(t, f).start()
	e := hs.edit(t, october(21), "Sync")
	hs.press(t, e, "Accept")
	if len(f.called("Answer")) != 0 {
		t.Fatal("answered before it is known to which")
	}
	hs.press(t, e, "Only This One")
	if got := f.called("Answer"); !slices.Equal(got, []string{"Answer this ACCEPTED"}) || len(hs.popovers) != 1 {
		t.Errorf("answered %q", got)
	}
}

func TestWhoAsksHasACardOfTheirContact(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	e := hs.edit(t, october(20), "Interview: Alan")
	hs.press(t, e, "\u2068Grace Hopper\u2069 invites you")
	if got, want := f.desk.Asked(), []string{"new Grace Hopper grace@example.org"}; !slices.Equal(got, want) {
		t.Errorf("the contacts were asked to %q, want %q", got, want)
	}
	grace := contactsapi.Mailbox{Name: "Grace Hopper", Address: "grace@example.org"}
	hs.do(func() { hs.c.writeTo(grace) })
	if got, want := f.called("Compose"), []string{"Compose Grace Hopper <grace@example.org>"}; !slices.Equal(got, want) {
		t.Errorf("the mail was asked to %q, want %q", got, want)
	}
	f.refuse("Compose", errDown)
	hs.do(func() { hs.c.writeTo(grace) })
	if got := hs.said().text; got != "Mail does not answer" {
		t.Errorf("it says %q where the mail does not answer", got)
	}
}

func TestOnlyWhoIsAskedAnswers(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	e := hs.edit(t, october(21), "Demo")
	if got := treetest.All[*invitation](e); len(got) != 0 {
		t.Error("an event of the user's own is answered")
	}
}

func TestPeopleAreInvitedByNameAndTold(t *testing.T) {
	f := aWeek(t)
	f.busy = map[string][]calendarapi.Taken{bea: {}}
	hs := newHarness(t, f).start()
	hs.key(nil, 'n', app.ModCtrl)
	e := hs.editing(t)
	hs.do(func() {
		e.title.SetText("Plan")
		e.guests.field.Input.SetText("Bea Smith <" + bea + ">, ")
	})
	hs.run(func() {
		if got := e.guests.can.Text(); got != "Everyone is free then" || !e.guests.can.Visible() {
			t.Errorf("says %q", got)
		}
	})
	hs.enter(e, e.title)
	if got := f.called("AddEvent"); !slices.Equal(got, []string{"AddEvent work Plan guests"}) {
		t.Errorf("asked %q", got)
	}
	again := hs.edit(t, october(21), "Plan")
	if got := again.event.Guests; len(got) != 1 || got[0].Person != (calendarapi.Person{Name: "Bea Smith", Address: bea}) || got[0].Answer != ical.AnswerNeeded {
		t.Errorf("invited %+v", got)
	}
}

func TestInvitingToAnEventThereIsAsksWhetherToTell(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	e := hs.edit(t, october(21), "Write the report")
	hs.do(func() { e.guests.field.Input.SetText(bea + ",") })
	hs.elsewhere(t)
	hs.press(t, hs.popover(t).Content, "Save")
	if got := f.called("ChangeEvent"); !slices.Equal(got, []string{"ChangeEvent all guests Write the report"}) {
		t.Errorf("asked %q", got)
	}
}

func TestAPersonDroppedOnTheGuestsIsInvited(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	e := hs.edit(t, october(21), "Write the report")
	dragged := transfer.EncodeLinks([]transfer.Link{{Title: "Bea Smith", Address: link.Address{Kind: link.Contact, ID: bea}.String()}})
	hs.do(func() { e.guests.field.Root.Drop(mediatype.TitledLink, dragged, widget.Point{}) })
	hs.run(func() {
		if got := addressesOf(e.event.Guests); len(got) != 1 || got[0].Addr != bea {
			t.Errorf("the guests are %v", got)
		}
	})
}

func TestWhatIsNoAddressIsNotInvited(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	e := hs.edit(t, october(21), "Write the report")
	hs.run(func() { e.guests.field.Input.SetText("somebody") })
	hs.enter(e, e.title)
	hs.run(func() {
		if e.over || !strings.Contains(e.guests.can.Text(), "somebody") {
			t.Errorf("it is closed: %v, and says %q", e.over, e.guests.can.Text())
		}
	})
	hs.elsewhere(t)
	if o := hs.said(); !strings.Contains(o.text, "somebody") || len(f.called("ChangeEvent")) != 0 {
		t.Errorf("says %+v", o)
	}
}

func TestWhenTheGuestsAreBusyShowsBesideTheDay(t *testing.T) {
	f := aWeek(t)
	f.contacts.Hold(nil, nil)
	f.busy = map[string][]calendarapi.Taken{bea: {taken(at(21, 15, 0), at(21, 17, 0))}}
	f.event(homeCalendar, "Review", at(21, 16, 0), at(21, 16, 30), func(d *calendarapi.Details) {
		d.Event.Guests = []calendarapi.Guest{
			{Person: calendarapi.Person{Name: "Bea", Address: bea}, Answer: ical.Accepted},
			{Person: calendarapi.Person{Name: "Alan", Address: "alan@example.net"}},
		}
	})
	hs := newHarness(t, f).start()
	hs.do(func() { hs.c.views.open(dayView) })
	e := hs.edit(t, october(21), "Review")
	if got := hs.titles(october(21), october(21)); !slices.Contains(got, "Bea") {
		t.Errorf("the day has %q", got)
	}
	hs.run(func() {
		if got, want := i18n.Unisolated(e.guests.can.Text()), "Bea is busy then. It is not known when Alan can come."; got != want {
			t.Errorf("says %q, want %q", got, want)
		}
		if got := e.guests.field.Input; got == nil || treetest.First[*widget.Chip](t, e).Text() != "Bea · Going" {
			t.Errorf("the guest is %q", treetest.First[*widget.Chip](t, e).Text())
		}
		e.when.starts.SetText("9:00")
		if got := i18n.Unisolated(e.guests.can.Text()); got != "It is not known when Alan can come." {
			t.Errorf("at nine it says %q", got)
		}
	})
	if got := f.called("Busy"); len(got) != 1 {
		t.Errorf("asked %q for one day", got)
	}
	hs.escape(t)
	if got := hs.titles(october(21), october(21)); slices.Contains(got, "Bea") {
		t.Errorf("left, the day still has %q", got)
	}
}

func TestATimeThatSuitsAllIsFound(t *testing.T) {
	f := aWeek(t)
	f.busy = map[string][]calendarapi.Taken{"": {taken(at(21, 10, 0), at(21, 12, 0))}, bea: {taken(at(21, 12, 30), at(21, 14, 0))}}
	hs := newHarness(t, f).start()
	hs.do(func() { hs.c.compose(hoursOf(21, 12, 13)) })
	e := hs.editing(t)
	hs.do(func() { e.guests.field.Input.SetText(bea + ",") })
	hs.press(t, e, "Find a Time")
	var offered []string
	hs.run(func() { offered = treetest.Labels(e.guests.times) })
	if want := []string{"Wed, Oct 21, 14:00 – 15:00", "Wed, Oct 21, 15:00 – 16:00", "Wed, Oct 21, 16:00 – 17:00"}; !slices.Equal(offered, want) {
		t.Fatalf("offers %q, want %q", offered, want)
	}
	hs.press(t, e, offered[1])
	hs.run(func() {
		if e.when.when != widget.EventWhen(hoursOf(21, 15, 16)) || len(e.guests.times.Children()) != 0 {
			t.Errorf("it is at %v", e.when.when)
		}
	})
}

func TestATimeToMeetIsWithinTheHoursOfWork(t *testing.T) {
	hs := newHarnessWith(t, aWeek(t), setup{options: func(o *config.CalendarConfig) {
		o.WorkHours = calendarOptions(t, "  work-hours: {from: \"12:30\", to: \"14:00\"}\n").WorkHours
	}}).start()
	hs.do(func() { hs.c.compose(hoursOf(21, 12, 13)) })
	e := hs.editing(t)
	hs.do(func() { e.guests.field.Input.SetText(bea + ",") })
	hs.press(t, e, "Find a Time")
	hs.run(func() {
		want := []string{"Wed, Oct 21, 12:30 – 13:30", "Thu, Oct 22, 12:30 – 13:30", "Fri, Oct 23, 12:30 – 13:30"}
		if offered := treetest.Labels(e.guests.times); !slices.Equal(offered, want) {
			t.Errorf("offers %q, want %q", offered, want)
		}
	})
}

func TestGuestsKeepWhatTheyAnswered(t *testing.T) {
	was := []calendarapi.Guest{
		{Person: calendarapi.Person{Name: "Room 4"}, Type: ical.Room},
		{Person: calendarapi.Person{Name: "Bea", Address: bea}, Answer: ical.Accepted},
		{Person: calendarapi.Person{Name: "Alan", Address: "alan@example.net"}},
	}
	got := guestsAt(was, append(addressesOf(was[1:2]), addressesOf([]calendarapi.Guest{{Person: calendarapi.Person{Address: "BEA@example.org"}}, {Person: calendarapi.Person{Address: "eve@example.org"}}})...))
	if len(got) != 3 || got[0] != was[0] || got[1] != was[1] || got[2].Person.Address != "eve@example.org" {
		t.Errorf("they are %+v", got)
	}
}

func TestARepetitionIsPutTogether(t *testing.T) {
	for _, tc := range []struct {
		name string
		by   func(r *repeatField)
		want string
		says string
	}{
		{"as it opens", func(*repeatField) {}, "FREQ=WEEKLY;WKST=MO", "Every week"},
		{"every third day", func(r *repeatField) { r.unit.OnSelect(0); r.every.OnValueChanged(3) }, "FREQ=DAILY;INTERVAL=3;WKST=MO", "Every 3 days"},
		{"on two days a week", func(r *repeatField) { r.day[4].SetActive(true) }, "FREQ=WEEKLY;BYDAY=WE,FR;WKST=MO", "Every week on Wed, Fri"},
		{"on the third Wednesday", func(r *repeatField) { r.unit.OnSelect(2); r.month.OnSelect(1) }, "FREQ=MONTHLY;BYDAY=3WE;WKST=MO", "Every month on the third Wednesday"},
		{"until a day", func(r *repeatField) { r.ends.OnSelect(endsOn) }, "FREQ=WEEKLY;UNTIL=20270121;WKST=MO", "Every week until Thu, Jan 21, 2027"},
		{"ten times", func(r *repeatField) { r.ends.OnSelect(endsAfter) }, "FREQ=WEEKLY;COUNT=10;WKST=MO", "Every week, 10 times"},
		{"for ever again", func(r *repeatField) { r.ends.OnSelect(endsAfter); r.ends.OnSelect(endsNever) }, "FREQ=WEEKLY;WKST=MO", "Every week"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hs := newHarness(t, aWeek(t)).start()
			e := hs.edit(t, october(21), "Lunch with Ana")
			hs.run(func() {
				if e.repeat.custom.Visible() {
					t.Error("what it is put together with is open before it is asked for")
				}
				e.repeat.usual.OnSelect(len(e.repeat.rules))
				tc.by(e.repeat)
				want, err := ical.ParseRule(tc.want, zone)
				if err != nil {
					t.Fatal(err)
				}
				if e.event.Rule != want.String() {
					t.Errorf("it is %q, want %q", e.event.Rule, want)
				}
				if got := hs.c.words.Rule(e.event.Rule); got != tc.says {
					t.Errorf("reads %q, want %q", got, tc.says)
				}
			})
		})
	}
}

func TestTheDaysOfAMonthToRepeatOn(t *testing.T) {
	hs := newHarness(t, aWeek(t))
	for day, want := range map[int][]string{
		21: {"on day 21", "on the third Wednesday"},
		26: {"on day 26", "on the fourth Monday", "on the last Monday"},
		30: {"on day 30", "on the last Friday"},
	} {
		var got []string
		hs.run(func() {
			for _, r := range monthly(october(day)) {
				said, _ := hs.c.words.DayOfMonth(r)
				got = append(got, said)
			}
		})
		if !slices.Equal(got, want) {
			t.Errorf("on the %d they are %q, want %q", day, got, want)
		}
	}
}
