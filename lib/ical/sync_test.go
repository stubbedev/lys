package ical

import (
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/mediatype"
)

// synced is a calendar of an event with lines in place of the ones of the
// same name in a full one, and more components beside it.
func synced(lines ...string) itemsync.Content {
	event := []string{
		"UID:u1", "DTSTAMP:20260101T000000Z", "SEQUENCE:1", "SUMMARY:Lunch", "DTSTART;TZID=Europe/Berlin:20260105T120000",
		"DTEND;TZID=Europe/Berlin:20260105T130000", "RRULE:FREQ=WEEKLY", "LOCATION:Noma", "CATEGORIES:Food,Work",
		"ATTENDEE;CN=Ana;PARTSTAT=NEEDS-ACTION:mailto:ana@example.org", "ATTENDEE;CN=Bo:mailto:bo@example.org", "X-OTHER:kept",
	}
	var after []string
	for _, l := range lines {
		if strings.HasPrefix(l, "BEGIN:") {
			after = append(after, l)
			continue
		}
		name := l[:strings.IndexAny(l, ";:")]
		replaced := false
		for i := 0; i < len(event); i++ {
			if strings.HasPrefix(event[i], name+":") || strings.HasPrefix(event[i], name+";") {
				if replaced {
					event = append(event[:i], event[i+1:]...)
					i--
					continue
				}
				event[i], replaced = l, true
			}
		}
		if !replaced {
			event = append(event, l)
		}
	}
	var beside []string
	for _, c := range after {
		if strings.HasPrefix(c, "BEGIN:VALARM") {
			event = append(event, c)
		} else {
			beside = append(beside, c+"\n")
		}
	}
	return itemsync.Content{Type: mediatype.Calendar, Data: "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:test\nBEGIN:VEVENT\n" +
		strings.Join(event, "\n") + "\nEND:VEVENT\n" + strings.Join(beside, "") + "END:VCALENDAR\n"}
}

const (
	attendeeAna   = "ATTENDEE;CN=Ana;PARTSTAT=NEEDS-ACTION:mailto:ana@example.org"
	attendeeBo    = "ATTENDEE;CN=Bo:mailto:bo@example.org"
	alarmTen      = "BEGIN:VALARM\nACTION:DISPLAY\nDESCRIPTION:x\nTRIGGER:-PT10M\nEND:VALARM"
	alarmHour     = "BEGIN:VALARM\nACTION:DISPLAY\nDESCRIPTION:x\nTRIGGER:-PT1H\nEND:VALARM"
	overrideMoved = "BEGIN:VEVENT\nUID:u1\nDTSTAMP:20260101T000000Z\nRECURRENCE-ID;TZID=Europe/Berlin:20260112T120000\nDTSTART;TZID=Europe/Berlin:20260112T150000\nSUMMARY:Lunch\nEND:VEVENT"
	overrideNamed = "BEGIN:VEVENT\nUID:u1\nDTSTAMP:20260101T000000Z\nRECURRENCE-ID;TZID=Europe/Berlin:20260112T120000\nDTSTART;TZID=Europe/Berlin:20260112T120000\nSUMMARY:Brunch\nEND:VEVENT"
)

// both has two ATTENDEE lines, which synced would take for one replaced.
func both(content itemsync.Content, attendees ...string) itemsync.Content {
	lines := strings.Split(content.Data, "\n")
	var out []string
	for _, l := range lines {
		if strings.HasPrefix(l, "ATTENDEE") {
			out = append(out, attendees...)
			attendees = nil
			continue
		}
		out = append(out, l)
	}
	content.Data = strings.Join(out, "\n")
	return content
}

func TestChangesToAnEventAreMergedByProperty(t *testing.T) {
	base := synced()
	for _, tc := range []struct {
		name                string
		base, local, remote itemsync.Content
		// want is what the merge says, empty for two changes that exclude
		// each other.
		want itemsync.Content
	}{
		{"two properties", base, synced("SUMMARY:Brunch"), synced("LOCATION:Geranium"), synced("SUMMARY:Brunch", "LOCATION:Geranium")},
		{"one property", base, synced("SUMMARY:Brunch"), synced("SUMMARY:Dinner"), itemsync.Content{}},
		{"one property to the same", base, synced("SUMMARY:Brunch", "COLOR:red"), synced("SUMMARY:Brunch"), synced("SUMMARY:Brunch", "COLOR:red")},
		{"a start and an end", base, synced("DTSTART;TZID=Europe/Berlin:20260105T113000"), synced("DTEND;TZID=Europe/Berlin:20260105T140000"), itemsync.Content{}},
		{"noise on both sides", base, synced("DTSTAMP:20260203T000000Z", "SEQUENCE:9", "SUMMARY:Brunch"), synced("DTSTAMP:20260202T000000Z", "SEQUENCE:10", "LOCATION:x"), synced("SUMMARY:Brunch", "LOCATION:x")},
		{"categories", base, synced("CATEGORIES:Food,Work,Fun"), synced("CATEGORIES:Work,Old"), synced("CATEGORIES:Work,Old,Fun")},
		{"a category put in another's place on both sides", base, synced("CATEGORIES:Work,A"), synced("CATEGORIES:Work,B"), itemsync.Content{}},
		{"two answers", base, both(base, strings.Replace(attendeeAna, "NEEDS-ACTION", "ACCEPTED", 1), attendeeBo), both(base, attendeeAna, "ATTENDEE;CN=Bo;PARTSTAT=DECLINED:MAILTO:bo@example.org"), both(base, strings.Replace(attendeeAna, "NEEDS-ACTION", "ACCEPTED", 1), "ATTENDEE;CN=Bo;PARTSTAT=DECLINED:MAILTO:bo@example.org")},
		{"one person's answer and what a server says of them", base, both(base, strings.Replace(attendeeAna, "NEEDS-ACTION", "ACCEPTED", 1), attendeeBo), both(base, strings.Replace(attendeeAna, "ATTENDEE", "ATTENDEE;SCHEDULE-STATUS=1.2", 1), attendeeBo), both(base, "ATTENDEE;CN=Ana;PARTSTAT=ACCEPTED;SCHEDULE-STATUS=1.2:mailto:ana@example.org", attendeeBo)},
		{"one person's answer twice", base, both(base, strings.Replace(attendeeAna, "NEEDS-ACTION", "ACCEPTED", 1), attendeeBo), both(base, strings.Replace(attendeeAna, "NEEDS-ACTION", "DECLINED", 1), attendeeBo), itemsync.Content{}},
		{"a person taken off who answered", base, both(base, attendeeBo), both(base, strings.Replace(attendeeAna, "NEEDS-ACTION", "DECLINED", 1), attendeeBo), itemsync.Content{}},
		{"two single times taken out", base, synced("EXDATE;TZID=Europe/Berlin:20260112T120000"), synced("EXDATE;TZID=Europe/Berlin:20260119T120000"), synced("EXDATE;TZID=Europe/Berlin:20260119T120000,20260112T120000")},
		{"a single time taken out of a series that moved", base, synced("EXDATE;TZID=Europe/Berlin:20260112T120000"), synced("DTSTART;TZID=Europe/Berlin:20260106T120000"), itemsync.Content{}},
		{"a single time changed of a series that moved", base, synced("RRULE:FREQ=DAILY"), synced(overrideMoved), itemsync.Content{}},
		{"a single time changed of a series renamed", base, synced("SUMMARY:Brunch"), synced(overrideMoved), synced("SUMMARY:Brunch", overrideMoved)},
		{"a single time changed twice", synced(overrideMoved), synced(strings.Replace(overrideMoved, "Lunch", "Tea", 1)), synced(strings.Replace(overrideMoved, "T150000", "T160000", 1)), synced(strings.Replace(strings.Replace(overrideMoved, "Lunch", "Tea", 1), "T150000", "T160000", 1))},
		{"a single time that both made otherwise", base, synced(overrideMoved), synced(overrideNamed), itemsync.Content{}},
		{"a single time put back that the other side changed", synced(overrideMoved), base, synced(strings.Replace(overrideMoved, "Lunch", "Tea", 1)), itemsync.Content{}},
		{"alarms", synced(alarmTen), synced(alarmTen, alarmHour), synced(), synced(alarmHour)},
		{"another alarm on both sides", synced(alarmTen), synced(alarmHour), synced(strings.Replace(alarmTen, "10M", "5M", 1)), itemsync.Content{}},
		{"an alarm that was heard on both sides", synced(alarmTen), synced(strings.Replace(alarmTen, "ACTION", "ACKNOWLEDGED:20260105T100000Z\nACTION", 1)), synced(strings.Replace(alarmTen, "ACTION", "ACKNOWLEDGED:20260105T110000Z\nACTION", 1), "SUMMARY:Tea"), synced(alarmTen, "SUMMARY:Tea")},
		{"a property the other side took away", base, both(base), synced("SUMMARY:Tea"), both(synced("SUMMARY:Tea"))},
		{"a new zone", base, synced("DTSTART;TZID=Custom:20260105T120000", "BEGIN:VTIMEZONE\nTZID:Custom\nEND:VTIMEZONE"), synced("SUMMARY:Tea"), synced("SUMMARY:Tea", "DTSTART;TZID=Custom:20260105T120000", "BEGIN:VTIMEZONE\nTZID:Custom\nEND:VTIMEZONE")},
	} {
		for _, turned := range []bool{false, true} {
			local, remote := tc.local, tc.remote
			if turned {
				local, remote = remote, local
			}
			got, ok := Rules{}.Merge(tc.base, local, remote)
			switch {
			case ok != (tc.want.Data != ""):
				t.Errorf("%s (turned %v): merged %v into\n%s", tc.name, turned, ok, got.Data)
			case ok && !(Rules{}).Same(got, tc.want):
				t.Errorf("%s (turned %v):\n%s\nwant\n%s", tc.name, turned, got.Data, tc.want.Data)
			case ok && (!strings.Contains(got.Data, "X-OTHER:kept") || got.Type != mediatype.Calendar):
				t.Errorf("%s (turned %v) lost a line or the type:\n%s", tc.name, turned, got.Data)
			}
		}
	}
}

func TestTheNewestCounterIsKept(t *testing.T) {
	got, ok := Rules{}.Merge(synced(), synced("SEQUENCE:9", "SUMMARY:x"), synced("SEQUENCE:10", "DTSTAMP:20260202T000000Z"))
	if !ok || !strings.Contains(got.Data, "SEQUENCE:10\n") || !strings.Contains(got.Data, "DTSTAMP:20260202T000000Z\n") {
		t.Fatalf("%v\n%s", ok, got.Data)
	}
}

func TestWhatAServerRewritesSaysTheSame(t *testing.T) {
	base := synced("BEGIN:VTIMEZONE\nTZID:Europe/Berlin\nEND:VTIMEZONE")
	lines := strings.Split(strings.TrimSpace(synced("DTSTAMP:20270101T000000Z", "SEQUENCE:3").Data), "\n")
	event := lines[4 : len(lines)-2]
	turned := append([]string{}, lines[:4]...)
	for i := range event {
		turned = append(turned, event[len(event)-1-i])
	}
	rewritten := itemsync.Content{Data: strings.NewReplacer("PRODID:test", "PRODID:server\nCALSCALE:GREGORIAN\nMETHOD:PUBLISH",
		"DTEND;TZID", "DTEND;VALUE=DATE-TIME;TZID", ";CN=Ana;PARTSTAT=NEEDS-ACTION", ";PARTSTAT=NEEDS-ACTION;CN=Ana", "CATEGORIES:Food,Work", "CATEGORIES:Work\nCATEGORIES:Food").
		Replace(strings.Join(append(turned, lines[len(lines)-2:]...), "\r\n"))}
	if !(Rules{}).Same(base, rewritten) {
		t.Errorf("another event:\n%s\n%s", base.Data, rewritten.Data)
	}
	for _, other := range []itemsync.Content{synced("SUMMARY:lunch"), synced(alarmTen), synced("CATEGORIES:Food"), synced("DTSTART;TZID=Europe/Paris:20260105T120000"), {}} {
		if (Rules{}).Same(base, other) {
			t.Errorf("the same event:\n%s", other.Data)
		}
	}
}

func TestACopyIsAnEntryOfItsOwnThatNobodyIsInvitedTo(t *testing.T) {
	got := Rules{}.Copy(synced("ORGANIZER:mailto:me@example.org", overrideMoved, alarmTen), "u2")
	c, err := Read([]byte(got.Data), nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.Data, "UID:u1") || strings.Count(got.Data, "UID:u2") != 2 {
		t.Errorf("the copy is\n%s", got.Data)
	}
	if series := c.Series(); len(series) != 1 {
		t.Errorf("the copy is %d series", len(series))
	}
	if e := c.Entries()[0]; !e.Silent() || len(e.Attendees) != 1 && len(e.Attendees) != 2 {
		t.Errorf("silent %v, attendees %v", e.Silent(), e.Attendees)
	}
	was, err := Read([]byte(synced().Data), nil)
	if err != nil || was.Entries()[0].Silent() {
		t.Errorf("an entry that is no copy is silent, %v", err)
	}
}

func FuzzMerge(f *testing.F) {
	f.Add(synced().Data, synced("SUMMARY:a", "CATEGORIES:x,y").Data, synced("LOCATION:b", "CATEGORIES:z", overrideMoved).Data)
	f.Add("BEGIN:VCALENDAR\na.X:1\na.X-ABLABEL:2", "BEGIN:VCALENDAR\nX:1", "")
	f.Fuzz(func(t *testing.T, base, local, remote string) {
		c := func(data string) itemsync.Content { return itemsync.Content{Data: data} }
		r := Rules{}
		if merged, ok := r.Merge(c(base), c(local), c(remote)); ok {
			if _, again := r.Merge(c(remote), merged, c(remote)); !again {
				t.Errorf("a merge cannot be merged into what it was made of:\n%q", merged.Data)
			}
		}
		if merged, ok := r.Merge(c(base), c(local), c(base)); ok && !r.Same(merged, c(local)) {
			t.Errorf("a change nobody else made became\n%q\nof\n%q", merged.Data, local)
		}
		if merged, ok := r.Merge(c(base), c(base), c(remote)); ok && !r.Same(merged, c(remote)) {
			t.Errorf("a server's change became\n%q\nof\n%q", merged.Data, remote)
		}
	})
}

func todoItem(lines ...string) itemsync.Content {
	return itemsync.Content{Type: mediatype.Calendar, Data: "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:test\n" + strings.Join(lines, "\n") + "\nEND:VCALENDAR\n"}
}

const (
	weekly     = "BEGIN:VTODO\nUID:u1\nDTSTAMP:20260101T000000Z\nSUMMARY:Water\nDUE;VALUE=DATE:20260105\nRRULE:FREQ=WEEKLY;COUNT=3\nPRIORITY:1\nX-OTHER:kept\nEND:VTODO"
	firstDone  = "BEGIN:VTODO\nUID:u1\nDTSTAMP:20260101T000000Z\nRECURRENCE-ID;VALUE=DATE:20260105\nSUMMARY:Water\nDUE;VALUE=DATE:20260105\nSTATUS:COMPLETED\nCOMPLETED:20260105T080000Z\nEND:VTODO"
	secondDone = "BEGIN:VTODO\nUID:u1\nDTSTAMP:20260101T000000Z\nRECURRENCE-ID;VALUE=DATE:20260112\nSUMMARY:Water\nDUE;VALUE=DATE:20260113\nSTATUS:COMPLETED\nCOMPLETED:20260112T080000Z\nEND:VTODO"
	thirdDone  = "BEGIN:VTODO\nUID:u1\nDTSTAMP:20260101T000000Z\nRECURRENCE-ID;VALUE=DATE:20260119\nSUMMARY:Water\nDUE;VALUE=DATE:20260119\nSTATUS:COMPLETED\nCOMPLETED:20260119T080000Z\nEND:VTODO"
	single     = "BEGIN:VTODO\nUID:u1\nDTSTAMP:20260101T000000Z\nSUMMARY:Water\nX-OTHER:kept\nEND:VTODO"
)

func TestTheNextTimeOfATodo(t *testing.T) {
	for _, tc := range []struct {
		name, due string
		item      itemsync.Content
		left      int
		done      bool
	}{
		{"one time", "", todoItem(single), 0, false},
		{"none done", "20260105", todoItem(weekly), 3, false},
		{"the first done", "20260112", todoItem(weekly, firstDone), 2, false},
		{"two done", "20260119", todoItem(weekly, firstDone, secondDone), 1, false},
		{"all done", "20260119", todoItem(weekly, firstDone, secondDone, thirdDone), 1, true},
	} {
		e, err := ItemTodo(tc.item, time.UTC)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		left := 0
		if e.Rule != nil {
			left = e.Rule.Count
		}
		due := ""
		if !e.End.IsZero() {
			due = e.End.Time.Format("20060102")
		}
		if due != tc.due || left != tc.left || e.DoneAt().IsZero() == tc.done || !e.RecurrenceID.IsZero() {
			t.Errorf("%s: due %q, %d left, done at %v", tc.name, due, left, e.DoneAt())
		}
	}
	for name, item := range map[string]itemsync.Content{
		"nothing":    todoItem(),
		"no file":    {Data: "x"},
		"an event":   synced(),
		"two todos":  todoItem(single, strings.Replace(single, "UID:u1", "UID:u2", 1)),
		"a bad date": todoItem(strings.Replace(single, "SUMMARY:Water", "DUE:soon", 1)),
	} {
		if e, err := ItemTodo(item, time.UTC); err == nil {
			t.Errorf("%s is the todo %+v", name, e)
		}
	}
}

func TestATodoIsChangedAsItsNextTime(t *testing.T) {
	now := time.Date(2026, 1, 13, 9, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		item itemsync.Content
		do   func(*Entry)
		has  []string
		not  []string
	}{
		{"named, one time", todoItem(single), func(e *Entry) { e.Summary = "Feed" }, []string{"SUMMARY:Feed", "X-OTHER:kept"}, []string{"SUMMARY:Water"}},
		{"named, each time", todoItem(weekly, firstDone), func(e *Entry) { e.Summary = "Feed" }, []string{"COUNT=3", "PRIORITY:1", "COMPLETED:20260105T080000Z"}, []string{"SUMMARY:Water", "RECURRENCE-ID;VALUE=DATE:20260112"}},
		{"done, this time", todoItem(weekly, firstDone), func(e *Entry) { e.Finish(now) }, []string{"COUNT=3", "RECURRENCE-ID;VALUE=DATE:20260112", "COMPLETED:20260113T090000Z", "SUMMARY:Water"}, nil},
		{"moved, this time", todoItem(weekly), func(e *Entry) { e.End.Time = e.End.Time.AddDate(0, 0, 1) }, []string{"DUE;VALUE=DATE:20260105", "DUE;VALUE=DATE:20260106", "RECURRENCE-ID;VALUE=DATE:20260105"}, nil},
		{"never again", todoItem(weekly, firstDone), func(e *Entry) { e.Rule = nil }, []string{"DUE;VALUE=DATE:20260112", "X-OTHER:kept"}, []string{"RRULE", "RECURRENCE-ID"}},
		{"each day from now on", todoItem(weekly, firstDone), func(e *Entry) { r := Repeat(Daily); e.Rule = &r }, []string{"DUE;VALUE=DATE:20260112", "RRULE:FREQ=DAILY"}, []string{"COUNT", "RECURRENCE-ID"}},
		{"not at all", todoItem(weekly, firstDone), func(*Entry) {}, []string{"COUNT=3", "RECURRENCE-ID;VALUE=DATE:20260105"}, []string{"RECURRENCE-ID;VALUE=DATE:20260112", "LAST-MODIFIED"}},
	} {
		to, err := ItemTodo(tc.item, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		tc.do(&to)
		got, err := WithTodo(tc.item, time.UTC, to, now)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		for _, want := range tc.has {
			if !strings.Contains(got.Data, want) {
				t.Errorf("%s: no %s in\n%s", tc.name, want, got.Data)
			}
		}
		for _, bad := range tc.not {
			if strings.Contains(got.Data, bad) {
				t.Errorf("%s: %s in\n%s", tc.name, bad, got.Data)
			}
		}
	}
	bad, err := ItemTodo(todoItem(weekly), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	bad.Start = At(now.AddDate(1, 0, 0))
	if got, err := WithTodo(todoItem(weekly), time.UTC, bad, now); err == nil {
		t.Errorf("due before it starts:\n%s", got.Data)
	}
}
