package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/transfer"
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
	hs := newHarness(t, f).startUnused()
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
	hs := newHarness(t, f).startUnused()
	d := &calendarDrop{newSideRow(widget.NewBox(widget.Row, 0, 0)), hs.c, teamCalendar}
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
	hs := newHarness(t, aWeek(t)).startUnused()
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
	hs := newHarness(t, f).startUnused()
	hs.do(func() { hs.c.take("invite.ics", calendarFile("REQUEST", "Board"), dropPlace{}) })
	card := hs.c.sheetBody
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
	hs := newHarness(t, f).startUnused()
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
		offered    []string
		data       []byte
		title      string
		guests     []string
	}{
		{"a person", mediatype.VCard, []string{mediatype.TitledLink, mediatype.URIList, mediatype.VCard, mediatype.Text}, card, "", []string{bea}},
		{"a mail", mediatype.Mail, []string{mediatype.Mail}, message, "Café plans", []string{bea}},
		{"words", mediatype.Text, []string{mediatype.Text}, []byte("Lunch\nwith Ana"), "Lunch with Ana", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hs := newHarness(t, aWeek(t)).startUnused()
			hs.do(func() {
				widget.ArrangeOwn(hs.c.Root(), windowBounds)
				at := hs.c.views.root.Bounds()
				d := treetest.All[*viewDrop](hs.c.Root())[0]
				if got := d.DragEnter(append([]string{mediatype.PNG}, tc.offered...), widget.Point{}); got != tc.kind {
					t.Errorf("it takes %q", got)
				}
				d.Drop(tc.kind, tc.data, widget.Point{X: at.X + at.W/2, Y: at.Y + at.H/2})
			})
			e := inSheet[*editor](t, hs)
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

const aboutDinner = "lys:message/work/dinner@example.org"

func TestALinkDroppedBeginsAnEventOrATodoThatOpensIt(t *testing.T) {
	links := func(l ...transfer.Link) []byte { return transfer.EncodeLinks(l) }
	dinner := transfer.Link{Title: "Dinner on Friday", Address: aboutDinner}
	for _, tc := range []struct {
		name        string
		data        []byte
		title, url  string
		note, opens string
	}{
		{"a message", links(dinner), "Dinner on Friday", aboutDinner, "", "Open the message"},
		{"a page", links(transfer.Link{Title: "Lake", Address: "https://lake.example/"}), "Lake", "https://lake.example/", "", "https://lake.example/"},
		{"without an address", links(transfer.Link{Title: "Kernel"}), "Kernel", "", "", ""},
		{"one that is not safe", links(transfer.Link{Title: "Run", Address: "steam://run/1"}), "Run", "", "", ""},
		{"several", links(dinner, transfer.Link{Title: "Kernel", Address: "lys:message/work/k@x"}), "Dinner on Friday", aboutDinner, "Kernel\nlys:message/work/k@x", "Open the message"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := aWeek(t)
			hs := newHarness(t, f).startUnused()
			check := func(what string, e *form, title, url, note string) {
				t.Helper()
				if title != tc.title || url != tc.url || note != tc.note {
					t.Errorf("%s is %q about %q with the note %q", what, title, url, note)
				}
				was := len(hs.opened)
				for _, b := range treetest.All[*widget.Button](e) {
					if labels := treetest.Labels(b); tc.opens != "" && slices.Equal(labels, []string{tc.opens}) {
						b.OnClick()
					}
				}
				if got := hs.opened[was:]; len(got) != len(tc.opens[:min(1, len(tc.opens))]) || len(got) == 1 && got[0] != tc.url {
					t.Errorf("%s opens %q", what, got)
				}
			}
			hs.do(func() {
				d := treetest.All[*viewDrop](hs.c.Root())[0]
				if got := d.DragEnter([]string{mediatype.URIList, mediatype.TitledLink, mediatype.Text}, widget.Point{}); got != mediatype.TitledLink {
					t.Errorf("a day takes %q", got)
				}
				d.Drop(mediatype.TitledLink, tc.data, widget.Point{})
			})
			event := inSheet[*editor](t, hs)
			hs.run(func() { check("the event", &event.form, event.event.Summary, event.event.URL, event.event.Description) })
			hs.do(event.leave)
			hs.do(func() {
				var on *todoDrop
				for _, d := range treetest.All[*todoDrop](hs.c.Root()) {
					if d.into == groceries {
						on = d
					}
				}
				if got := on.DragEnter([]string{mediatype.TitledLink}, widget.Point{}); got != mediatype.TitledLink {
					t.Errorf("a list takes %q", got)
				}
				if got := on.DragEnter([]string{mediatype.Calendar}, widget.Point{}); got != "" {
					t.Errorf("of a calendar a list takes %q", got)
				}
				on.Drop(mediatype.TitledLink, tc.data, widget.Point{})
			})
			todo := inSheet[*todoEditor](t, hs)
			hs.run(func() { check("the todo", &todo.form, todo.todo.Summary, todo.todo.URL, todo.todo.Description) })
			hs.do(todo.save)
			if !slices.ContainsFunc(f.todos, func(k calendarapi.Task) bool {
				return k.List == groceries && k.Todo.Summary == tc.title && k.Todo.URL == tc.url
			}) {
				t.Errorf("the list has %+v", f.todos)
			}
		})
	}
}

func TestATodoThatIsGivenUpOrHasNoNameIsNotAdded(t *testing.T) {
	for name, end := range map[string]func(*harness, *todoEditor){
		"given up": func(hs *harness, e *todoEditor) { hs.do(e.leave) },
		"no name": func(hs *harness, e *todoEditor) {
			hs.do(func() {
				e.title.SetText("")
				e.save()
			})
		},
	} {
		f := aWeek(t)
		hs := newHarness(t, f).startUnused()
		hs.do(func() { hs.c.composeTodo(groceries, calendarapi.Todo{Summary: "Pay"}) })
		end(hs, inSheet[*todoEditor](t, hs))
		if got := f.called("AddTodo"); len(got) != 0 {
			t.Errorf("%s: it asked %q", name, got)
		}
	}
}

func TestATodoWithoutAListToGoToSaysSo(t *testing.T) {
	f := aWeek(t)
	f.calendars = slices.DeleteFunc(f.calendars, func(k calendarapi.Calendar) bool { return k.Holds.Todos })
	hs := newHarness(t, f).startUnused()
	hs.do(func() { hs.c.composeTodo("", calendarapi.Todo{Summary: "Pay"}) })
	if got := hs.said().text; got != locale.T().Get("calendar-no-list") || len(hs.popovers) != 0 {
		t.Errorf("it opens %d and says %q", len(hs.popovers), got)
	}
}

func TestACalendarIsSavedToAFile(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).startUnused()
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
	hs := newHarness(t, f).startUnused()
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
