package msgraph_test

import (
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dav/davtest"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/msgraph"
	"github.com/stubbedev/lys/lib/msgraph/graphtest"
)

// file is a calendar of components, whose zones are the tz database's.
func file(components ...string) itemsync.Content {
	text := "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:test\n" + strings.Join(components, "\n") + "\nEND:VCALENDAR\n"
	return itemsync.Content{Type: mediatype.Calendar, Data: strings.ReplaceAll(text, "\n", "\r\n")}
}

// vevent is an event of the series or time u1 with lines.
func vevent(lines ...string) string {
	return "BEGIN:VEVENT\nUID:u1\nDTSTAMP:20260101T000000Z\n" + strings.Join(lines, "\n") + "\nEND:VEVENT"
}

// calendar is the user's calendar on a new server.
func calendar(t *testing.T, now func() time.Time) (*graphtest.Server, *msgraph.Calendar, *graphtest.Folder) {
	t.Helper()
	s := graphtest.Start(t, graphtest.Behaviour{})
	held := s.AddCalendar("work", true)
	return s, client(t, s, now).Calendar(msgraph.Collection{ID: "work", Default: true, Owner: graphtest.Owner}), held
}

// create makes an item that has to come back as it was sent.
func create(t *testing.T, r itemsync.Remote, c itemsync.Content) itemsync.Item {
	t.Helper()
	made, err := r.Create(t.Context(), "one", c)
	if err != nil {
		t.Fatal(err)
	}
	if !(ical.Rules{}).Same(made.Content, c) {
		t.Fatalf("what was made came back as\n%s\nwant\n%s", made.Data, c.Data)
	}
	return made
}

// has checks properties of a resource, given as JSON.
func has(t *testing.T, held graphtest.Props, want string) {
	t.Helper()
	var props map[string]any
	if err := json.Unmarshal([]byte(want), &props); err != nil {
		t.Fatal(err)
	}
	for name, value := range props {
		got, _ := json.Marshal(held[name])
		if wanted, _ := json.Marshal(value); string(got) != string(wanted) {
			t.Errorf("the server has %s: %s, want %s", name, got, wanted)
		}
	}
}

// fetched is the item at ref as the engine would store it, which kept c.
func fetched(t *testing.T, r itemsync.Partial, ref itemsync.Ref, c itemsync.Content) itemsync.Item {
	t.Helper()
	items, err := r.Fetch(t.Context(), []itemsync.Ref{ref})
	if err != nil || len(items) != 1 {
		t.Fatalf("fetched %v, %v", items, err)
	}
	items[0].Content, _ = r.Whole(c, items[0].Content)
	return items[0]
}

const rich = "SUMMARY:Lunch\nDESCRIPTION:With Bo\\, twice\nLOCATION:Noma\nDTSTART;TZID=Europe/Copenhagen:20261203T120000\n" +
	"DTEND;TZID=Europe/Copenhagen:20261203T130000\nCATEGORIES:Work,Food\nCLASS:PRIVATE\nPRIORITY:2\nX-OTHER:kept\nCOLOR:red\n" +
	"ORGANIZER;CN=Ada:mailto:" + graphtest.Owner + "\nATTENDEE;CN=Ada;PARTSTAT=ACCEPTED;ROLE=CHAIR:mailto:" + graphtest.Owner + "\n" +
	"ATTENDEE;CN=Bo;ROLE=OPT-PARTICIPANT;X-SEAT=4:mailto:bo@example.org\n" +
	"BEGIN:VALARM\nACTION:DISPLAY\nDESCRIPTION:x\nTRIGGER:-PT15M\nEND:VALARM\nBEGIN:VALARM\nACTION:DISPLAY\nDESCRIPTION:y\nTRIGGER:-P1D\nEND:VALARM"

func TestAnEventSaysTheSameOnBothSides(t *testing.T) {
	_, r, held := calendar(t, always)
	c := file(vevent(rich))
	made := create(t, r, c)
	has(t, held.Items()[string(made.Ref)], `{
		"subject": "Lunch", "body": {"contentType": "text", "content": "With Bo, twice"}, "location": {"displayName": "Noma"},
		"start": {"dateTime": "2026-12-03T11:00:00.0000000", "timeZone": "UTC"}, "end": {"dateTime": "2026-12-03T12:00:00.0000000", "timeZone": "UTC"},
		"originalStartTimeZone": "W. Europe Standard Time", "isAllDay": false, "categories": ["Food", "Work"], "sensitivity": "private",
		"importance": "high", "showAs": "busy", "isReminderOn": true, "reminderMinutesBeforeStart": 15,
		"attendees": [{"emailAddress": {"name": "Bo", "address": "bo@example.org"}, "type": "optional"}]
	}`)

	// Another client moves it, and what the server has no place for stays,
	// as does the zone that the server has another name for.
	held.Put(string(made.Ref), graphtest.Props{
		"start":      graphtest.Props{"dateTime": "2026-12-03T14:00:00", "timeZone": "Romance Standard Time"},
		"end":        graphtest.Props{"dateTime": "2026-12-03T15:00:00", "timeZone": "Romance Standard Time"},
		"importance": "normal",
		"attendees": []graphtest.Props{{
			"emailAddress": graphtest.Props{"name": "Bo", "address": "bo@example.org"}, "type": "required", "status": graphtest.Props{"response": "declined"},
		}},
	})
	now := fetched(t, r, made.Ref, made.Content)
	want := file(vevent(strings.NewReplacer(
		"T120000", "T140000", "T130000", "T150000", "PRIORITY:2\n", "", "Europe/Copenhagen", "Europe/Paris",
		"ROLE=OPT-PARTICIPANT;X-SEAT=4", "PARTSTAT=DECLINED;ROLE=REQ-PARTICIPANT;X-SEAT=4",
	).Replace(rich)))
	if !(ical.Rules{}).Same(now.Content, want) {
		t.Errorf("moved there it is\n%s\nwant\n%s", now.Data, want.Data)
	}

	// Only what was changed here is sent.
	held.Put(string(made.Ref), graphtest.Props{"body": graphtest.Props{"contentType": "html", "content": "<b>With Bo</b>"}, "showAs": "oof"})
	now = fetched(t, r, made.Ref, now.Content)
	again := now.Content
	again.Data = strings.Replace(again.Data, "SUMMARY:Lunch", "SUMMARY:Dinner", 1)
	if _, err := r.Replace(t.Context(), itemsync.Stamp{Ref: now.Ref, ETag: now.ETag}, again); err != nil {
		t.Fatal(err)
	}
	has(t, held.Items()[string(made.Ref)], `{"subject": "Dinner", "showAs": "oof", "body": {"contentType": "html", "content": "<b>With Bo</b>"}}`)
}

func TestEventsOfEveryKindOfTime(t *testing.T) {
	for _, tc := range []struct{ name, event, held string }{
		{"a day", "SUMMARY:x\nDTSTART;VALUE=DATE:20261224", `{"isAllDay": true, "start": {"dateTime": "2026-12-24T00:00:00.0000000", "timeZone": "UTC"}, "end": {"dateTime": "2026-12-25T00:00:00.0000000", "timeZone": "UTC"}}`},
		{"a floating time", "SUMMARY:x\nDTSTART:20261224T100000\nDTEND:20261224T110000", `{"isAllDay": false, "start": {"dateTime": "2026-12-24T09:00:00.0000000", "timeZone": "UTC"}}`},
		{"a moment", "SUMMARY:x\nDTSTART:20261224T100000Z\nSTATUS:TENTATIVE", `{"showAs": "tentative", "end": {"dateTime": "2026-12-24T10:00:00.0000000", "timeZone": "UTC"}, "originalStartTimeZone": "UTC", "isReminderOn": false}`},
		{"free", "SUMMARY:x\nDTSTART;TZID=America/New_York:20261224T100000\nTRANSP:TRANSPARENT", `{"showAs": "free", "originalStartTimeZone": "Eastern Standard Time"}`},
		{"a copy, whose guests nobody writes to", "SUMMARY:x\nDTSTART:20261224T100000Z\nORGANIZER;SCHEDULE-AGENT=CLIENT:mailto:" + graphtest.Owner + "\nATTENDEE;SCHEDULE-AGENT=CLIENT:mailto:bo@example.org", `{"attendees": []}`},
		{"another's, whose guests have been written to", "SUMMARY:x\nDTSTART:20261224T100000Z\nORGANIZER:mailto:cy@example.org\nATTENDEE:mailto:bo@example.org", `{"attendees": []}`},
		{"a day of each month", "SUMMARY:x\nDTSTART;TZID=Europe/Berlin:20261224T100000\nRRULE:FREQ=MONTHLY;INTERVAL=3;COUNT=4", `{"recurrence": {"pattern": {"type": "absoluteMonthly", "interval": 3, "dayOfMonth": 24}, "range": {"type": "numbered", "startDate": "2026-12-24", "numberOfOccurrences": 4}}}`},
		{"a weekday of each month", "SUMMARY:x\nDTSTART;TZID=Europe/Berlin:20261224T100000\nRRULE:FREQ=MONTHLY;BYDAY=-1TH", `{"recurrence": {"pattern": {"type": "relativeMonthly", "interval": 1, "daysOfWeek": ["thursday"], "index": "last"}, "range": {"type": "noEnd", "startDate": "2026-12-24"}}}`},
		{"the second working day", "SUMMARY:x\nDTSTART;TZID=Europe/Berlin:20261224T100000\nRRULE:FREQ=MONTHLY;BYDAY=TH,FR;BYSETPOS=2", `{"recurrence": {"pattern": {"type": "relativeMonthly", "interval": 1, "daysOfWeek": ["thursday", "friday"], "index": "second"}, "range": {"type": "noEnd", "startDate": "2026-12-24"}}}`},
		{"each year", "SUMMARY:x\nDTSTART;VALUE=DATE:20261224\nRRULE:FREQ=YEARLY", `{"recurrence": {"pattern": {"type": "absoluteYearly", "interval": 1, "month": 12, "dayOfMonth": 24}, "range": {"type": "noEnd", "startDate": "2026-12-24"}}}`},
		{"a weekday of each year", "SUMMARY:x\nDTSTART;VALUE=DATE:20261224\nRRULE:FREQ=YEARLY;BYMONTH=11;BYDAY=4TH", `{"recurrence": {"pattern": {"type": "relativeYearly", "interval": 1, "month": 11, "daysOfWeek": ["thursday"], "index": "fourth"}, "range": {"type": "noEnd", "startDate": "2026-12-24"}}}`},
		{"until before it starts that day", "SUMMARY:x\nDTSTART;TZID=Europe/Berlin:20261224T100000\nRRULE:FREQ=WEEKLY;WKST=SU;UNTIL=20270107T080000Z", `{"recurrence": {"pattern": {"type": "weekly", "interval": 1, "daysOfWeek": ["thursday"], "firstDayOfWeek": "sunday"}, "range": {"type": "endDate", "startDate": "2026-12-24", "endDate": "2027-01-06"}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, r, held := calendar(t, always)
			c := file(vevent(tc.event))
			made := create(t, r, c)
			has(t, held.Items()[string(made.Ref)], tc.held)
			if now := fetched(t, r, made.Ref, c); !(ical.Rules{}).Same(now.Content, c) {
				t.Errorf("read again it is\n%s\nwant\n%s", now.Data, c.Data)
			}
			// Without what was kept it says the same, as far as Microsoft can.
			bare, err := r.Fetch(t.Context(), []itemsync.Ref{made.Ref})
			if err != nil {
				t.Fatal(err)
			}
			if again, _ := r.Whole(bare[0].Content, c); !(ical.Rules{}).Same(again, bare[0].Content) && !strings.Contains(tc.event, "ATTENDEE") {
				t.Errorf("a stranger reads\n%s\nwhich is not the same as\n%s", bare[0].Data, c.Data)
			}
		})
	}
}

func TestWhatMicrosoftCannotBeToldIsRefused(t *testing.T) {
	for name, c := range map[string]itemsync.Content{
		"each hour":                     file(vevent("DTSTART:20261224T100000Z\nRRULE:FREQ=HOURLY")),
		"two days of a month":           file(vevent("DTSTART:20261224T100000Z\nRRULE:FREQ=MONTHLY;BYMONTHDAY=1,15")),
		"the last day of a month":       file(vevent("DTSTART:20261224T100000Z\nRRULE:FREQ=MONTHLY;BYMONTHDAY=-1")),
		"the fifth Monday":              file(vevent("DTSTART:20261224T100000Z\nRRULE:FREQ=MONTHLY;BYDAY=5MO")),
		"every other day but Sundays":   file(vevent("DTSTART:20261224T100000Z\nRRULE:FREQ=DAILY;INTERVAL=2;BYDAY=MO,TU,WE,TH,FR,SA")),
		"dates beside a rule":           file(vevent("DTSTART:20261224T100000Z\nRDATE:20261226T100000Z")),
		"another from some time on":     file(vevent("DTSTART:20261201T100000Z\nRRULE:FREQ=DAILY"), vevent("DTSTART:20261205T110000Z\nRECURRENCE-ID;RANGE=THISANDFUTURE:20261205T100000Z")),
		"by a clock that Windows lacks": file(vevent("DTSTART;TZID=Antarctica/Troll:20261224T100000\nRRULE:FREQ=DAILY")),
		"two events":                    file(vevent("DTSTART:20261224T100000Z"), strings.Replace(vevent("DTSTART:20261224T100000Z"), "u1", "u2", 1)),
		"a todo":                        file("BEGIN:VTODO\nUID:u1\nDTSTAMP:20260101T000000Z\nEND:VTODO"),
		"a time that does not read":     file(vevent("DTSTART:soon")),
		"no calendar":                   {Type: mediatype.Calendar, Data: "x"},
	} {
		t.Run(name, func(t *testing.T) {
			_, r, held := calendar(t, always)
			if _, err := r.Create(t.Context(), "one", c); !errors.Is(err, itemsync.ErrRefused) {
				t.Errorf("made, %v", err)
			}
			if items := held.Items(); len(items) != 0 {
				t.Errorf("the server has %v", items)
			}
		})
	}
}

const (
	standup = "SUMMARY:Standup\nDTSTART;TZID=Europe/Berlin:20261201T100000\nDTEND;TZID=Europe/Berlin:20261201T101500\nRRULE:FREQ=DAILY;COUNT=20"
	later   = "SUMMARY:Standup\nRECURRENCE-ID;TZID=Europe/Berlin:20261203T100000\nDTSTART;TZID=Europe/Berlin:20261203T140000\nDTEND;TZID=Europe/Berlin:20261203T141500"
	without = "\nEXDATE;TZID=Europe/Berlin:20261204T100000"
)

func TestASeriesHasItsExceptionsInOneItem(t *testing.T) {
	_, r, held := calendar(t, always)
	made := create(t, r, file(vevent(standup+without), vevent(later)))
	id := string(made.Ref)
	there := held.Items()[id]
	if got := there["cancelledOccurrences"].([]any); len(got) != 1 || !strings.HasSuffix(got[0].(string), ".2026-12-04") {
		t.Errorf("taken out are %v", got)
	}
	if got := there["exceptionOccurrences"].([]any); len(got) != 1 {
		t.Fatalf("the exceptions are %v", got)
	}
	replace := func(at itemsync.Item, c itemsync.Content) itemsync.Item {
		t.Helper()
		now, err := r.Replace(t.Context(), itemsync.Stamp{Ref: at.Ref, ETag: at.ETag}, c)
		if err != nil {
			t.Fatal(err)
		}
		if !(ical.Rules{}).Same(now.Content, c) {
			t.Fatalf("it came back as\n%s\nwant\n%s", now.Data, c.Data)
		}
		return now
	}
	now := replace(made, file(vevent(standup+without+",20261205T100000"), vevent(later), vevent(strings.ReplaceAll(strings.Replace(later, "Standup", "Retro", 1), "20261203", "20261207"))))
	if got := held.Items()[id]; len(got["cancelledOccurrences"].([]any)) != 2 || len(got["exceptionOccurrences"].([]any)) != 2 {
		t.Errorf("the server has %v", got)
	}

	// Another client changes one time, which changes the version of all.
	held.PutInstead(id, "2026-12-08", graphtest.Props{"subject": "Review"})
	if _, err := r.Replace(t.Context(), itemsync.Stamp{Ref: now.Ref, ETag: now.ETag}, now.Content); !errors.Is(err, itemsync.ErrConflict) {
		t.Errorf("written over a series with another exception: %v", err)
	}
	seen := fetched(t, r, made.Ref, now.Content)
	if !strings.Contains(seen.Data, "SUMMARY:Review") || !strings.Contains(seen.Data, "SUMMARY:Retro") || strings.Count(seen.Data, "UID:u1") != 4 {
		t.Errorf("the series is\n%s", seen.Data)
	}

	// A time that was taken out cannot come back, but one that is otherwise
	// can be as the others again.
	if _, err := r.Replace(t.Context(), itemsync.Stamp{Ref: seen.Ref, ETag: seen.ETag}, file(vevent(standup))); !errors.Is(err, itemsync.ErrRefused) {
		t.Errorf("a time that was taken out was put back: %v", err)
	}
	if _, err := r.Replace(t.Context(), itemsync.Stamp{Ref: seen.Ref, ETag: seen.ETag}, file(vevent(standup+without+",20261205T100000"))); err != nil {
		t.Fatal(err)
	}
	for _, x := range held.Items()[id]["exceptionOccurrences"].([]any) {
		has(t, x.(graphtest.Props), `{"subject": "Standup"}`)
		start := x.(graphtest.Props)["start"].(map[string]any)["dateTime"].(string)
		if !strings.Contains(start, "T09:00") {
			t.Errorf("a time of the series is still at %s", start)
		}
	}
}

// A series that was not made whole when the connection broke is made again,
// not taken for one whose exceptions somebody took back.
func TestAnUnfinishedSeriesIsMadeAgain(t *testing.T) {
	c := file(vevent(standup+without), vevent(later))
	for name, breaks := range map[string]string{"before a time is taken out": http.MethodDelete, "before a time is changed": http.MethodPatch} {
		t.Run(name, func(t *testing.T) {
			s, r, held := calendar(t, always)
			s.Decide(davtest.Once(func(r *http.Request) bool { return r.Method == breaks }, davtest.Fate{Drop: true}))
			if _, err := r.Create(t.Context(), "one", c); err == nil {
				t.Fatal("made with a connection that broke")
			}
			if len(held.Items()) != 1 {
				t.Fatalf("the server has %v", held.Items())
			}
			found, err := r.Find(t.Context(), "one")
			if found != nil || err != nil || len(held.Items()) != 0 {
				t.Fatalf("found %+v, %v; the server has %v", found, err, held.Items())
			}
			made := create(t, r, c)
			if found, err = r.Find(t.Context(), "one"); err != nil || found == nil || found.Ref != made.Ref {
				t.Errorf("found %+v, %v", found, err)
			}
		})
	}
}

// Microsoft writes to the guests of an event at every request that changes it.
func TestGuestsHearOfASeriesOnceItIsWhole(t *testing.T) {
	const (
		people = "\nORGANIZER:mailto:" + graphtest.Owner + "\nATTENDEE:mailto:bo@example.org"
		cy     = "\nATTENDEE:mailto:cy@example.org"
	)
	same := file(vevent(standup+without+people), vevent(later+people))
	more := file(vevent(standup+without+people), vevent(later+people+cy))
	patch := func(n int) func(*http.Request) bool {
		return func(r *http.Request) bool {
			if r.Method == http.MethodPatch {
				n--
			}
			return n == 0
		}
	}
	for _, tc := range []struct {
		name string
		c    itemsync.Content
		// broken is the request the connection breaks at, nil for none.
		broken func(*http.Request) bool
		// first is what guests are told until then, and all once it is
		// made again too.
		first, all []string
	}{
		{"made at once", same, nil, nil, []string{"invited bo@example.org"}},
		{"stopped before a time is taken out", same, func(r *http.Request) bool { return r.Method == http.MethodDelete }, nil, []string{"invited bo@example.org"}},
		{"stopped before the last request", same, patch(2), nil, []string{"invited bo@example.org"}},
		{"with a guest at one time", more, nil, nil, []string{"invited bo@example.org", "invited cy@example.org on 2026-12-03"}},
		{"stopped before the guest of one time", more, patch(3), []string{"invited bo@example.org"}, []string{"invited bo@example.org", "invited cy@example.org on 2026-12-03"}},
		{
			"stopped before it says that it is done", more, patch(4),
			[]string{"invited bo@example.org", "invited cy@example.org on 2026-12-03"},
			[]string{"invited bo@example.org", "invited cy@example.org on 2026-12-03"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r, held := calendar(t, always)
			var told []string
			if tc.broken != nil {
				s.Decide(davtest.Once(tc.broken, davtest.Fate{Drop: true}))
				if _, err := r.Create(t.Context(), "one", tc.c); err == nil {
					t.Fatal("made with a connection that broke")
				}
				if told = s.Told(); !slices.Equal(told, tc.first) {
					t.Errorf("guests were told %q before it was whole, want %q", told, tc.first)
				}
				if found, err := r.Find(t.Context(), "one"); found != nil || err != nil {
					t.Fatalf("found %+v, %v", found, err)
				}
			}
			made := create(t, r, tc.c)
			if told = append(told, s.Told()...); !slices.Equal(told, tc.all) {
				t.Errorf("guests were told %q, want %q", told, tc.all)
			}
			if found, err := r.Find(t.Context(), "one"); err != nil || found == nil || found.Ref != made.Ref || len(held.Items()) != 1 {
				t.Errorf("found %+v, %v; the server has %d", found, err, len(held.Items()))
			}
		})
	}
}

func TestAnInvitationIsAnswered(t *testing.T) {
	invitation := graphtest.Props{
		"subject": "Lunch", "organizer": graphtest.Props{"emailAddress": graphtest.Props{"name": "Bo", "address": "bo@example.org"}},
		"start":          graphtest.Props{"dateTime": "2026-12-03T10:00:00", "timeZone": "UTC"},
		"end":            graphtest.Props{"dateTime": "2026-12-03T11:00:00", "timeZone": "UTC"},
		"responseStatus": graphtest.Props{"response": "notResponded"},
		"attendees":      []graphtest.Props{{"emailAddress": graphtest.Props{"address": graphtest.Owner}, "type": "required", "status": graphtest.Props{"response": "none"}}},
	}
	for answer, want := range map[ical.Answer]string{ical.Accepted: "accepted", ical.Tentative: "tentativelyAccepted", ical.Declined: ""} {
		t.Run(string(answer), func(t *testing.T) {
			_, r, held := calendar(t, always)
			held.Put("i", invitation)
			now := fetched(t, r, "i", itemsync.Content{})
			answered := now.Content
			answered.Data = strings.Replace(answered.Data, "PARTSTAT=NEEDS-ACTION", "PARTSTAT="+string(answer), 1)
			if answered == now.Content {
				answered.Data = strings.Replace(answered.Data, "ATTENDEE;", "ATTENDEE;PARTSTAT="+string(answer)+";", 1)
			}
			item, err := r.Replace(t.Context(), itemsync.Stamp{Ref: now.Ref, ETag: now.ETag}, answered)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(item.Data, "PARTSTAT="+string(answer)) {
				t.Errorf("it came back as\n%s", item.Data)
			}
			there, ok := held.Items()["i"]
			if ok != (want != "") {
				t.Fatalf("on the server it is %v", there)
			}
			if ok {
				has(t, there, `{"responseStatus": {"response": "`+want+`"}}`)
			}
		})
	}
}

// described is c with another description.
func described(t *testing.T, c itemsync.Content, text string) itemsync.Content {
	t.Helper()
	cal, err := ical.Read([]byte(c.Data), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	entries := cal.Entries()
	entries[0].Description = text
	out, err := ical.Item("test", time.UTC, entries...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func description(t *testing.T, c itemsync.Content) string {
	t.Helper()
	cal, err := ical.Read([]byte(c.Data), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	return cal.Entries()[0].Description
}

// A meeting whose body does not say how to join it any more is none.
func TestADescriptionLeavesHowToJoinTheMeeting(t *testing.T) {
	const link = "https://teams.microsoft.com/l/meetup-join/19%3ameeting?context=%7b%22Tid%22%7d&x=1"
	escaped := html.EscapeString(link)
	own := "<p>Does <b>this</b> work?</p>\r\n"
	page := func(inside string) string {
		return "<html>\r\n<head>\r\n<style>p {}</style></head>\r\n<body>\r\n" + inside + "</body>\r\n</html>\r\n"
	}
	for _, tc := range []struct {
		name, content string
		// text is the new description made from the one that was read, "" for
		// another title alone.
		text func(string) string
		// want is what the description says then before how to join, and
		// refused a change that is not made.
		want    string
		refused bool
	}{
		{"another text", page(own + graphtest.Joining(link)), func(was string) string { return strings.Replace(was, "Does this work?", "Does <this>\nfit & suit?", 1) }, "Does <this>\nfit & suit?", false},
		{"a text alone", page(own + graphtest.Joining(link)), func(string) string { return "See you" }, "See you", false},
		{"no text", page(own + graphtest.Joining(link)), func(was string) string { return was[strings.Index(was, "____"):] }, "", false},
		{"a text where there was none", page(graphtest.Joining(link)), func(was string) string { return "New\n" + was }, "New", false},
		{"all in one block", page("<div>" + own + graphtest.Joining(link) + "</div>"), func(was string) string { return strings.Replace(was, "work", "fit", 1) }, "Does this fit?", false},
		{"how to join changed", page(own + graphtest.Joining(link)), func(was string) string { return strings.Replace(was, "291", "292", 1) }, "", true},
		{"a part of how to join", page(own + graphtest.Joining(link)), func(string) string { return "x\nConference ID: 291 633 251#" }, "", true},
		{"a body that ends otherwise", page(own + `<a href="` + escaped + `">Join</a>`), func(string) string { return "x" }, "", true},
		{"a line that nothing to join follows", page(own + "<p>" + strings.Repeat("_", 40) + "</p><!-- " + escaped + " -->"), func(string) string { return "x" }, "", true},
		{"another title", page(own + graphtest.Joining(link)), nil, "Does this work?", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, r, held := calendar(t, always)
			held.Put("m", graphtest.Props{
				"subject": "Lunch", "isOnlineMeeting": true, "onlineMeeting": graphtest.Props{"joinUrl": link}, "body": graphtest.Props{"contentType": "html", "content": tc.content},
				"start": graphtest.Props{"dateTime": "2026-12-03T10:00:00", "timeZone": "UTC"}, "end": graphtest.Props{"dateTime": "2026-12-03T11:00:00", "timeZone": "UTC"},
			})
			before := held.Items()["m"]["body"].(map[string]any)["content"].(string)
			now := fetched(t, r, "m", itemsync.Content{})
			c := now.Content
			if tc.text == nil {
				c.Data = strings.Replace(c.Data, "SUMMARY:Lunch", "SUMMARY:Dinner", 1)
			} else {
				c = described(t, c, tc.text(description(t, c)))
			}
			done, err := r.Replace(t.Context(), itemsync.Stamp{Ref: now.Ref, ETag: now.ETag}, c)
			if errors.Is(err, itemsync.ErrRefused) != tc.refused || err != nil && !tc.refused {
				t.Fatalf("changed, %v", err)
			}
			there := held.Items()["m"]
			after := there["body"].(map[string]any)["content"].(string)
			if there["isOnlineMeeting"] != true || (tc.refused || tc.text == nil) && after != before {
				t.Errorf("the server has %v", there)
			}
			if tc.refused {
				return
			}
			got := description(t, done.Content)
			said, joining, ok := strings.Cut(got, "____")
			if strings.TrimSpace(said) != tc.want || !ok || !strings.Contains(joining, link) || !strings.Contains(joining, "Conference ID: 291 633 251#") {
				t.Errorf("it says %q, and before how to join it was to say %q", got, tc.want)
			}
		})
	}
}

// refs are what a look tells of.
func refs(ch itemsync.Changes) []string {
	out := []string{}
	for _, c := range ch.Changed {
		out = append(out, string(c.Ref))
	}
	for _, ref := range ch.Removed {
		out = append(out, "-"+string(ref))
	}
	slices.Sort(out)
	return out
}

func TestALookAtACalendarTellsWhatChanged(t *testing.T) {
	now := today
	s, r, held := calendar(t, func() time.Time { return now })
	single := func(day string) graphtest.Props {
		return graphtest.Props{
			"start": graphtest.Props{"dateTime": day + "T10:00:00", "timeZone": "UTC"}, "end": graphtest.Props{"dateTime": day + "T11:00:00", "timeZone": "UTC"},
		}
	}
	series := single("2026-12-01")
	series["recurrence"] = graphtest.Props{"pattern": graphtest.Props{"type": "daily", "interval": 1}, "range": graphtest.Props{"type": "noEnd", "startDate": "2026-12-01"}}
	held.Put("near", single("2026-12-03"))
	held.Put("far", single("2031-01-01"))
	held.Put("series", series)
	var since itemsync.Token
	look := func(complete bool, want ...string) {
		t.Helper()
		ch, err := r.Changes(t.Context(), since)
		if err != nil {
			t.Fatal(err)
		}
		if got := refs(ch); ch.Complete != complete || !slices.Equal(got, want) {
			t.Errorf("a look told %v, complete %v, want %v, %v", got, ch.Complete, want, complete)
		}
		since = ch.Next
	}
	look(true, "far", "near", "series")
	look(false)
	held.PutInstead("series", "2026-12-05", graphtest.Props{"subject": "x"})
	look(false, "series")
	held.Put("near", graphtest.Props{"subject": "y"})
	look(false, "near")
	held.Put("far", graphtest.Props{"subject": "z"})
	look(false)
	held.Delete("near")
	look(true, "far", "series")
	now = now.Add(23 * time.Hour)
	look(false)
	now = now.Add(time.Hour)
	look(true, "far", "series")
	s.ForgetTokens()
	for _, unknown := range []itemsync.Token{since, "x", "listed"} {
		if _, err := r.Changes(t.Context(), unknown); !errors.Is(err, itemsync.ErrToken) {
			t.Errorf("the token %q: %v", unknown, err)
		}
	}
}
