package ical

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func bea() Person { return Person{Address: "BEA@example.com"} }

// invitation is an organizer's series of four days, without its alarm.
func invitation(more ...string) []string {
	return append([]string{event("UID:m", "SEQUENCE:2", "DTSTAMP:20260401T000000Z", "SUMMARY:Plan", "DTSTART;TZID=Europe/Copenhagen:20260602T100000", "DTEND;TZID=Europe/Copenhagen:20260602T110000",
		"RRULE:FREQ=DAILY;COUNT=4", "ORGANIZER;CN=Ann:mailto:ann@example.com", "ATTENDEE;RSVP=TRUE;X-NUM-GUESTS=2:mailto:bea@example.com", "ATTENDEE:mailto:carl@example.com")}, more...)
}

func answers(e Entry) string {
	var out []string
	for _, a := range e.Attendees {
		out = append(out, string(a.Answer))
	}
	return strings.Join(out, " ")
}

// sent is a message as its reader has it.
func sent(t *testing.T, message *Calendar, method Method) *Calendar {
	t.Helper()
	again, err := Read(message.Encode(), time.UTC)
	if err != nil || len(again.Faults()) != 0 || again.Method() != method || strings.Contains(string(message.Encode()), compAlarm) {
		t.Fatalf("%v\n%s", err, message.Encode())
	}
	return again
}

func TestAnInvitationGoesOutIsAnsweredAndTheAnswerComesBack(t *testing.T) {
	copenhagen := location(t, "Europe/Copenhagen")
	organizers := read(t, copenhagen, append(invitation(), standup()...)...)
	invite, err := organizers.Invitation(Matter{UID: "m", Now: editedAt()})
	if err != nil {
		t.Fatal(err)
	}
	invite = sent(t, invite, Request)
	if e := invite.Entries(); len(e) != 1 || e[0].Sequence != 2 || !e[0].Stamp.Equal(editedAt()) {
		t.Fatalf("the invitation is %s", invite.Encode())
	}
	kept, err := Apply(nil, invite, editedAt())
	if err != nil || kept.Method() != "" {
		t.Fatalf("%s %v", kept.Encode(), err)
	}

	later := editedAt().Add(time.Hour)
	whole, err := kept.Answer(Matter{UID: "m", Now: later}, bea(), Accepted, "see you")
	if err != nil {
		t.Fatal(err)
	}
	reply := sent(t, whole.Message, Reply)
	if e := reply.Entries()[0]; answers(e) != "ACCEPTED" || e.Comment != "see you" || e.Sequence != 2 || !e.Stamp.Equal(later) || !strings.Contains(string(reply.Encode()), "X-NUM-GUESTS=2") {
		t.Errorf("the reply is %s", reply.Encode())
	}
	if e := whole.Calendar.Entries()[0]; answers(e) != "ACCEPTED NEEDS-ACTION" || e.Attendees[0].Asked || e.Sequence != 2 {
		t.Errorf("the answered calendar is %s", whole.Calendar.Encode())
	}
	organizers, err = Apply(organizers, reply, later)
	if err != nil || answers(organizers.Entries()[0]) != "ACCEPTED NEEDS-ACTION" || len(organizers.Entries()) != 1+len(standup()) {
		t.Fatalf("%v", err)
	}

	third := shownAt(t, whole.Calendar, "m", "0604").ID
	one, err := whole.Calendar.Answer(Matter{UID: "m", ID: third, Now: later.Add(time.Hour)}, bea(), Declined, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := brief(one.Calendar); got != "0602T10Plan 0603T10Plan 0604T10Plan 0605T10Plan" || len(one.Calendar.Entries()) != 2 || answers(one.Calendar.Entries()[1]) != "DECLINED NEEDS-ACTION" {
		t.Errorf("declining one: %s\n%s", got, one.Calendar.Encode())
	}
	organizers, err = Apply(organizers, sent(t, one.Message, Reply), later)
	if err != nil {
		t.Fatal(err)
	}
	if o := shownAt(t, organizers, "m", "0604"); answers(*o.Entry) != "DECLINED NEEDS-ACTION" {
		t.Errorf("the organizer has %s", organizers.Encode())
	}
	if o := shownAt(t, organizers, "m", "0603"); answers(*o.Entry) != "ACCEPTED NEEDS-ACTION" {
		t.Errorf("the organizer has the other times %s", answers(*o.Entry))
	}

	earlier, err := kept.Answer(Matter{UID: "m", Now: editedAt()}, bea(), Tentative, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(organizers, earlier.Message, later); !errors.Is(err, ErrOutdated) {
		t.Errorf("an answer sent before the known one: %v", err)
	}
}

func TestAnUpdateTakesThePlaceOfOlderEntriesAndKeepsTheReadersOwn(t *testing.T) {
	alarm := "BEGIN:VALARM\r\nACTION:AUDIO\r\nTRIGGER:-PT5M\r\nEND:VALARM\r\nEND:VEVENT"
	known := strings.NewReplacer("END:VEVENT", alarm, "bea@", "bea@", "RSVP=TRUE;", "PARTSTAT=ACCEPTED;").Replace(invitation()[0])
	single := event("UID:m", "SEQUENCE:2", "DTSTAMP:20260401T000000Z", "SUMMARY:Alone", "RECURRENCE-ID:20260603T080000Z", "DTSTART:20260603T120000Z", "DTEND:20260603T130000Z", "ORGANIZER:mailto:ann@example.com")
	kept := func() *Calendar { return read(t, time.UTC, known, single) }
	message := func(replace ...string) *Calendar {
		return read(t, time.UTC, "METHOD:REQUEST", strings.NewReplacer(replace...).Replace(invitation()[0]))
	}
	for _, c := range []struct {
		name, want, answers string
		message             *Calendar
		err                 error
	}{
		{"the same again", "0602T10Plan 0603T12Alone 0604T10Plan 0605T10Plan", "ACCEPTED NEEDS-ACTION", message(), nil},
		{"another word", "0602T10Talk 0603T12Alone 0604T10Talk 0605T10Talk", "ACCEPTED NEEDS-ACTION", message("Plan", "Talk", "20260401", "20260402"), nil},
		{"another time", "0602T09Plan+2 0603T09Plan+2 0604T09Plan+2 0605T09Plan+2", "NEEDS-ACTION NEEDS-ACTION", message("SEQUENCE:2", "SEQUENCE:3", "20260602T10", "20260602T09"), nil},
		{
			"one time alone", "0602T10Plan 0603T12Alone 0604T07One 0605T10Plan", "ACCEPTED NEEDS-ACTION",
			read(t, time.UTC, "METHOD:REQUEST", event("UID:m", "SEQUENCE:3", "SUMMARY:One", "RECURRENCE-ID:20260604T080000Z", "DTSTART:20260604T070000Z", "DTEND:20260604T080000Z", "ORGANIZER:mailto:ann@example.com")), nil,
		},
		{"an older one", "", "", message("SEQUENCE:2", "SEQUENCE:1"), ErrOutdated},
		{"one sent before", "", "", message("20260401", "20260301"), ErrOutdated},
		{"somebody else's", "", "", message("ann@", "eve@"), ErrOtherOrganizer},
	} {
		got, err := Apply(kept(), c.message, editedAt())
		if !errors.Is(err, c.err) {
			t.Errorf("%s: %v, want %v", c.name, err, c.err)
		}
		if err != nil || c.err != nil {
			continue
		}
		base := got.Entries()[slices.IndexFunc(got.Entries(), func(e Entry) bool { return e.RecurrenceID.IsZero() })]
		if brief(got) != c.want || answers(base) != c.answers || len(base.Alarms) != 1 || got.Method() != "" {
			t.Errorf("%s: %s, %s; want %s, %s\n%s", c.name, brief(got), answers(base), c.want, c.answers, got.Encode())
		}
	}
	other := read(t, time.UTC, standup()...)
	if got, err := Apply(other, message(), editedAt()); err != nil || len(got.Entries()) != 5 {
		t.Errorf("an invitation to what is not known: %v", err)
	}
}

func TestACancellationCallsOffAllOrOne(t *testing.T) {
	copenhagen := location(t, "Europe/Copenhagen")
	organizers := read(t, copenhagen, invitation()...)
	id := shownAt(t, organizers, "m", "0603").ID
	off := func(c *Calendar) string {
		from := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
		return strings.Join(occurring(c, from, from.AddDate(0, 1, 0)), ", ")
	}
	for _, c := range []struct {
		name string
		m    Matter
		want string
	}{
		{"all", Matter{UID: "m", Now: editedAt()}, "0602T1000-0602T1100 off Plan, 0603T1000-0603T1100 off Plan, 0604T1000-0604T1100 off Plan, 0605T1000-0605T1100 off Plan"},
		{"one", Matter{UID: "m", ID: id, Now: editedAt()}, "0602T1000-0602T1100 Plan, 0603T1000-0603T1100 off Plan, 0604T1000-0604T1100 Plan, 0605T1000-0605T1100 Plan"},
	} {
		message, err := organizers.Cancellation(c.m)
		if err != nil {
			t.Fatal(err)
		}
		message = sent(t, message, Cancel)
		if e := message.Entries(); len(e) != 1 || e[0].Sequence != 3 || !e[0].Cancelled() {
			t.Errorf("%s: %s", c.name, message.Encode())
		}
		got, err := Apply(read(t, copenhagen, invitation()...), message, editedAt())
		if err != nil || off(got) != c.want {
			t.Errorf("%s: %v\n got %s\nwant %s", c.name, err, off(got), c.want)
		}
		if again, err := Apply(got, message, editedAt()); err != nil || off(again) != c.want {
			t.Errorf("%s, told twice: %s, %v", c.name, off(again), err)
		}
	}
	message, err := organizers.Cancellation(Matter{UID: "m", Now: editedAt()}, bea())
	if err != nil || len(message.Entries()[0].Attendees) != 1 {
		t.Errorf("called off for one: %v", err)
	}
	if _, err := organizers.Cancellation(Matter{UID: "m"}, Person{Address: "eve@example.com"}); !errors.Is(err, ErrNotInvited) {
		t.Errorf("called off for one who is not invited: %v", err)
	}
	newer := read(t, copenhagen, strings.Replace(invitation()[0], "SEQUENCE:2", "SEQUENCE:9", 1))
	if _, err := Apply(newer, message, editedAt()); !errors.Is(err, ErrOutdated) {
		t.Errorf("an old cancellation: %v", err)
	}
	from := read(t, copenhagen, "METHOD:CANCEL", event("UID:m", "SEQUENCE:3", "RECURRENCE-ID;RANGE=THISANDFUTURE:20260604T080000Z", "DTSTART:20260604T080000Z", "ORGANIZER:mailto:ann@example.com"))
	want := "0602T1000-0602T1100 Plan, 0603T1000-0603T1100 Plan, 0604T1000-0604T1100 off Plan, 0605T1000-0605T1100 off Plan"
	if got, err := Apply(organizers, from, editedAt()); err != nil || off(got) != want {
		t.Errorf("called off from one on: %s, %v", off(got), err)
	}
}

func TestACounterProposesAnotherTimeThatTheOrganizerTakes(t *testing.T) {
	copenhagen := location(t, "Europe/Copenhagen")
	kept := read(t, copenhagen, invitation()...)
	o := shownAt(t, kept, "m", "0603")
	for _, c := range []struct {
		name string
		m    Matter
		want string
	}{
		{"one", Matter{UID: "m", ID: o.ID, Now: editedAt()}, "0602T10Plan 0603T14Plan 0604T10Plan 0605T10Plan"},
		{"all", Matter{UID: "m", Now: editedAt()}, "0603T14Plan 0604T14Plan 0605T14Plan 0606T14Plan"},
	} {
		proposal := o.Shown()
		proposal.Start.Time, proposal.End.Time = proposal.Start.Time.Add(4*time.Hour), proposal.End.Time.Add(4*time.Hour)
		message, err := kept.Counter(c.m, bea(), proposal, "later?")
		if err != nil {
			t.Fatal(err)
		}
		message = sent(t, message, Counter)
		if e := message.Entries()[0]; e.Sequence != 2 || e.Comment != "later?" {
			t.Errorf("%s: %s", c.name, message.Encode())
		}
		got, err := Apply(kept, message, editedAt())
		if err != nil || brief(got) != c.want {
			t.Errorf("%s: %s, %v; want %s", c.name, brief(got), err, c.want)
			continue
		}
		if e := got.Entries()[len(got.Entries())-1]; e.Sequence != 3 || e.Comment != "" {
			t.Errorf("%s: taken it is %+v", c.name, e)
		}
	}
	if _, err := kept.Counter(Matter{UID: "m"}, Person{Address: "eve@example.com"}, o.Shown(), ""); !errors.Is(err, ErrNotInvited) {
		t.Errorf("a proposal of one who is not invited: %v", err)
	}
}

func TestAMessageOfOrAboutNobodyIsRefused(t *testing.T) {
	kept := read(t, time.UTC, invitation()...)
	alone := read(t, time.UTC, event("UID:m", "DTSTART:20260603T080000Z", "ATTENDEE:mailto:bea@example.com"))
	reply := func(who string) *Calendar {
		return read(t, time.UTC, "METHOD:REPLY", event("UID:m", "DTSTAMP:20260502T000000Z", "DTSTART:20260602T080000Z", "ORGANIZER:mailto:ann@example.com", "ATTENDEE;PARTSTAT=ACCEPTED:mailto:"+who))
	}
	if _, err := kept.Answer(Matter{UID: "m"}, Person{Address: "eve@example.com"}, Accepted, ""); !errors.Is(err, ErrNotInvited) {
		t.Errorf("an answer of one who is not invited: %v", err)
	}
	if _, err := alone.Answer(Matter{UID: "m"}, bea(), Accepted, ""); !errors.Is(err, ErrNoOrganizer) {
		t.Errorf("an answer to nobody: %v", err)
	}
	if _, err := alone.Invitation(Matter{UID: "m"}); !errors.Is(err, ErrNoOrganizer) {
		t.Errorf("an invitation of nobody: %v", err)
	}
	if _, err := kept.Invitation(Matter{UID: "x"}); !errors.Is(err, ErrNoOccurrence) {
		t.Errorf("an invitation to nothing: %v", err)
	}
	if _, err := Apply(kept, reply("eve@example.com"), editedAt()); !errors.Is(err, ErrNotInvited) {
		t.Errorf("the reply of one who is not invited: %v", err)
	}
	if _, err := Apply(nil, reply("bea@example.com"), editedAt()); !errors.Is(err, ErrNoOccurrence) {
		t.Errorf("a reply about nothing: %v", err)
	}
	if got, err := Apply(kept, reply("bea@example.com"), editedAt()); err != nil || answers(got.Entries()[0]) != "ACCEPTED NEEDS-ACTION" {
		t.Errorf("a reply without a sequence: %v", err)
	}
	if _, err := Apply(kept, read(t, time.UTC, "METHOD:REFRESH"), editedAt()); !errors.Is(err, ErrMethod) {
		t.Errorf("a method that is not known: %v", err)
	}
}

func TestFreeAndBusyTimesAreAskedForAndTold(t *testing.T) {
	at := editedAt()
	ask := FreeBusy{
		UID: "f", Organizer: &Person{Name: "Ann", Address: "ann@example.com"}, Start: at, End: at.AddDate(0, 0, 1), Stamp: at,
		Attendees: []Attendee{{Name: "bea@example.com", Address: "bea@example.com", Answer: AnswerNeeded, Role: RoleRequired, Type: Individual}},
	}
	tell := ask
	tell.Taken = []Taken{{at, at.Add(time.Hour), Busy}, {at.Add(2 * time.Hour), at.Add(3 * time.Hour), BusyTentative}}
	for method, f := range map[Method]FreeBusy{Request: ask, Reply: tell} {
		c, err := Read(NewFreeBusy("p", method, f).Encode(), time.UTC)
		if err != nil || c.Method() != method {
			t.Fatal(err)
		}
		got, err := c.FreeBusy()
		if err != nil || len(got) != 1 {
			t.Fatal(got, err)
		}
		if g := got[0]; g.UID != "f" || *g.Organizer != *f.Organizer || !slices.Equal(g.Attendees, f.Attendees) || !g.Start.Equal(f.Start) || !g.End.Equal(f.End) || !g.Stamp.Equal(f.Stamp) || !slices.Equal(g.Taken, f.Taken) {
			t.Errorf("%s reads as %+v, want %+v", method, g, f)
		}
	}
	c := read(t, time.UTC, "BEGIN:VFREEBUSY\r\nFREEBUSY:20260501T100000Z/PT1H,20260501T120000Z/20260501T123000Z\r\nEND:VFREEBUSY")
	if got, err := c.FreeBusy(); err != nil || len(got[0].Taken) != 2 || got[0].Taken[0].End.Hour() != 11 || got[0].Taken[1].How != Busy {
		t.Errorf("%+v, %v", got, err)
	}
	if got, err := read(t, time.UTC, "BEGIN:VFREEBUSY\r\nFREEBUSY:soon\r\nEND:VFREEBUSY").FreeBusy(); err == nil {
		t.Errorf("a time that is none reads as %+v", got)
	}
}

func TestWhatIsBroughtBackIsNewerThanItsCallingOff(t *testing.T) {
	was := read(t, time.UTC, append(invitation(), standup()...)...)
	invite, err := was.Invitation(Matter{UID: "m", Now: editedAt()})
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := Apply(nil, sent(t, invite, Request), editedAt())
	if err != nil {
		t.Fatal(err)
	}
	called, err := was.Cancellation(Matter{UID: "m", Now: editedAt()})
	if err != nil {
		t.Fatal(err)
	}
	if theirs, err = Apply(theirs, sent(t, called, Cancel), editedAt()); err != nil || !theirs.Entries()[0].Cancelled() {
		t.Fatalf("called off: %v", err)
	}
	later := editedAt().Add(time.Minute)
	back := was.Newer(Matter{UID: "m", Now: later}, called)
	if got, want := brief(back), brief(was); got != want {
		t.Errorf("back as %s, want %s", got, want)
	}
	for i, e := range back.Entries() {
		if known := was.Entries()[i]; e.UID == "m" && e.Sequence != 4 || e.UID != "m" && (e.Sequence != known.Sequence || !e.Stamp.Equal(known.Stamp)) {
			t.Errorf("%s has the sequence %d", e.UID, e.Sequence)
		}
	}
	if invite, err = back.Invitation(Matter{UID: "m", Now: later}); err != nil {
		t.Fatal(err)
	}
	if theirs, err = Apply(theirs, sent(t, invite, Request), later); err != nil || theirs.Entries()[0].Cancelled() {
		t.Errorf("their calendar did not take it back: %v", err)
	}
}

func TestAMessageDoesNotSayWhoSendsIt(t *testing.T) {
	c := read(t, location(t, "Europe/Copenhagen"), invitation()...).Hushed("m")
	if !c.Entries()[0].Silent() || c.Hushed("other").Announced("m").Entries()[0].Silent() || !c.Announced("other").Entries()[0].Silent() {
		t.Error("it is not said who writes to the people of the one entry")
	}
	m, err := c.Invitation(Matter{UID: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(m.Encode()), paramAgent) || !c.Entries()[0].Silent() {
		t.Errorf("the message is\n%s", m.Encode())
	}
}
