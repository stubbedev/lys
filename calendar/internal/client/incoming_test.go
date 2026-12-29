package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/widget"
)

// calendarFile is a calendar with one event, of method unless it is "".
func calendarFile(method, summary string) []byte {
	lines := []string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//test//EN"}
	if method != "" {
		lines = append(lines, "METHOD:"+method)
	}
	lines = append(lines, "BEGIN:VEVENT", "UID:u1", "DTSTAMP:20261001T000000Z", "DTSTART:20261022T070000Z", "DTEND:20261022T080000Z",
		"ORGANIZER;CN=Grace Hopper:mailto:grace@example.org", "SUMMARY:"+summary, "END:VEVENT", "END:VCALENDAR", "")
	return []byte(strings.Join(lines, "\r\n"))
}

func (hs *harness) lastChoice(t *testing.T) (c choice) {
	t.Helper()
	hs.run(func() {
		if len(hs.choices) == 0 {
			t.Fatal("nothing is asked")
		}
		c = hs.choices[len(hs.choices)-1]
	})
	return c
}

func TestAFileIsAddedToTheCalendarChosenAndTakenBackByUndo(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	hs.disk.held["/tmp/trip.ics"], hs.files = calendarFile("", "Trip"), []string{"/tmp/trip.ics"}
	hs.do(hs.c.importFiles)
	asked := hs.lastChoice(t)
	for _, k := range f.calendars {
		if slices.Contains(asked.options, k.Look.Name) == k.ReadOnly {
			t.Errorf("%q, read-only %v, among %q", k.Look.Name, k.ReadOnly, asked.options)
		}
	}
	hs.do(func() { asked.chose(0) })
	if got := hs.titles(october(22), october(22)); !slices.Contains(got, "Trip") {
		t.Errorf("the day has %q", got)
	}
	hs.do(hs.said().do)
	if got := hs.titles(october(22), october(22)); slices.Contains(got, "Trip") {
		t.Errorf("undone the day has %q", got)
	}
}

func TestAFileDroppedOnACalendarGoesIntoIt(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	d := &calendarDrop{widget.NewBox(widget.Row, 0, 0), hs.c, teamCalendar}
	if got := d.DragEnter([]string{mediatype.Text, mediatype.Calendar}, widget.Point{}); got != mediatype.Calendar {
		t.Errorf("it takes %q", got)
	}
	if got := d.DragEnter([]string{mediatype.Text}, widget.Point{}); got != "" {
		t.Errorf("of words it takes %q", got)
	}
	hs.do(func() { d.Drop(mediatype.Calendar, calendarFile("", "Trip"), widget.Point{}) })
	if got := f.called("Import"); !slices.Equal(got, []string{"Import " + string(teamCalendar)}) || len(hs.choices) != 0 {
		t.Errorf("imported %q, asked %d times", got, len(hs.choices))
	}
}

func TestAFileThatCannotBeTakenInSaysSo(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	for _, tc := range []struct {
		name string
		data []byte
		// held is whether it is on the disk, and again whether trying again is
		// offered.
		held, again bool
	}{
		{name: "gone.ics", again: true},
		{name: "notes.txt", data: []byte("nothing much"), held: true},
		{name: "empty.ics", data: []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nEND:VCALENDAR\r\n"), held: true},
	} {
		if tc.held {
			hs.disk.held["/tmp/"+tc.name] = tc.data
		}
		hs.do(func() { hs.c.openFiles([]string{"/tmp/" + tc.name}, dropPlace{}) })
		if got := hs.said(); !strings.Contains(got.text, tc.name) || (got.do != nil) != tc.again {
			t.Errorf("%s says %q, to try again %v", tc.name, got.text, got.do != nil)
		}
	}
	if len(hs.popovers)+len(hs.choices) != 0 {
		t.Error("it opened something")
	}
}

func TestAnInvitationInAFileIsAnsweredThere(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	hs.do(func() { hs.c.take("invite.ics", calendarFile("REQUEST", "Board"), dropPlace{}) })
	card := hs.popover(t).Content
	hs.run(func() {
		if labels := treetest.Labels(card); !slices.Contains(labels, "Board") || !slices.Contains(labels, "\u2068Grace Hopper\u2069 invites you") {
			t.Errorf("it says %q", labels)
		}
	})
	if len(f.called("Import")) != 0 {
		t.Error("added before it is answered")
	}
	hs.press(t, card, "Maybe")
	if got := f.called("AnswerMessage"); !slices.Equal(got, []string{"AnswerMessage TENTATIVE"}) || hs.said().do == nil {
		t.Errorf("answered %q", got)
	}
}

func TestWhatOthersSendAboutAnEventIsHandedOn(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	cancel := calendarFile("CANCEL", "Board")
	hs.do(func() { hs.c.take("cancel.ics", cancel, dropPlace{}) })
	known := hs.said().text
	f.refuse("Receive", calendarapi.ErrNoSuchEntry)
	hs.do(func() { hs.c.take("cancel.ics", cancel, dropPlace{}) })
	if got := hs.said(); len(f.called("Receive")) != 2 || got.text == known || got.do != nil {
		t.Errorf("of an event that is not there it says %q", got.text)
	}
}

func TestWhatIsDroppedOnADayBeginsAnEventThere(t *testing.T) {
	card := []byte("BEGIN:VCARD\r\nVERSION:4.0\r\nFN:Bea Smith\r\nEMAIL:bea@example.org\r\nEND:VCARD\r\n")
	message := []byte("From: Bea Smith <bea@example.org>\r\nSubject: =?utf-8?q?Caf=C3=A9_plans?=\r\n\r\nHello\r\n")
	for _, tc := range []struct {
		name, kind string
		data       []byte
		title      string
		guests     []string
	}{
		{"a person", mediatype.VCard, card, "", []string{bea}},
		{"a mail", mediatype.Mail, message, "Café plans", []string{bea}},
		{"words", mediatype.Text, []byte("Lunch\nwith Ana"), "Lunch with Ana", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hs := newHarness(t, aWeek(t)).start()
			hs.do(func() {
				widget.ArrangeOwn(hs.c.Root(), windowBounds)
				at := hs.c.views.root.Bounds()
				d := treetest.All[*viewDrop](hs.c.Root())[0]
				if got := d.DragEnter([]string{mediatype.PNG, tc.kind}, widget.Point{}); got != tc.kind {
					t.Errorf("it takes %q", got)
				}
				d.Drop(tc.kind, tc.data, widget.Point{X: at.X + at.W/2, Y: at.Y + at.H/2})
			})
			e := hs.editing(t)
			hs.run(func() {
				var guests []string
				for _, g := range e.event.Guests {
					guests = append(guests, g.Person.Address)
				}
				if e.title.Text() != tc.title || !slices.Equal(guests, tc.guests) {
					t.Errorf("it is %q with %q", e.title.Text(), guests)
				}
			})
		})
	}
}

func TestACalendarIsSavedToAFile(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	hs.do(hs.c.exportCalendar)
	asked := hs.lastChoice(t)
	k := f.calendars[0]
	hs.do(func() { asked.chose(0) })
	path := "/home/" + k.Look.Name + ical.Extension
	if got := string(hs.disk.held[path]); got != "all of "+string(k.ID) {
		t.Errorf("%s has %q", path, got)
	}
	f.refuse("Export", errDown)
	hs.do(func() { asked.chose(0) })
	if got := hs.said(); got.do == nil || !strings.Contains(got.text, k.Look.Name) {
		t.Errorf("a failure says %q", got.text)
	}
}

func TestACalendarOnTheWebIsFollowedOnlyOnceAgreedTo(t *testing.T) {
	const feed = "webcal://example.org/holidays.ics"
	f := aWeek(t)
	hs := newHarness(t, f).start()
	hs.do(func() { hs.c.Open([]string{feed}) })
	if len(f.called("AddCalendar")) != 0 {
		t.Fatal("followed without asking")
	}
	asked := hs.lastChoice(t)
	hs.do(func() { asked.chose(0) })
	if _, ok := hs.c.calendar(feed); !ok {
		t.Error("it is not among the calendars")
	}
	hs.do(hs.said().do)
	hs.reread()
	if _, ok := hs.c.calendar(feed); ok {
		t.Error("undone it is still there")
	}
}
