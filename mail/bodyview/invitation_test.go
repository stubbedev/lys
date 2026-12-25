package bodyview

import (
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/ical/icaltest"
	"github.com/stubbedev/lys/mail/body"
)

func pageOf(t *testing.T, shown body.Shown) string {
	t.Helper()
	src, err := Source(shown, look, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	return string(src.HTML)
}

func TestAnInvitationShowsAsACardAboveTheMessage(t *testing.T) {
	for name, shown := range map[string]body.Shown{
		"a page": body.Markup{HTML: []byte("<p>Please come</p>"), Invitation: icaltest.Sample()},
		"text":   body.Text{Text: []byte("Please come"), Invitation: icaltest.Sample()},
	} {
		page := pageOf(t, shown)
		at := 0
		for _, want := range []string{"Team meeting", "8:30\u202fAM", "9:30\u202fAM", "Room 4", `href="mailto:ann@example.com"`, "Holiday", "Please come"} {
			i := strings.Index(page[at:], want)
			if i < 0 {
				t.Fatalf("%s: no %q in its place: %s", name, want, page)
			}
			at += i
		}
		if strings.Contains(page, "The plan, briefly.") {
			t.Errorf("%s: a message with text of its own repeats what the event says: %s", name, page)
		}
	}
}

func TestAnInvitationAloneSaysWhatTheEventDoes(t *testing.T) {
	page := pageOf(t, body.Text{Text: []byte("\r\n"), Invitation: icaltest.Sample()})
	for _, want := range []string{"The plan, briefly.", `href="https://example.com/agenda"`} {
		if !strings.Contains(page, want) {
			t.Errorf("no %q: %s", want, page)
		}
	}
}

func TestACancelledEventSaysSo(t *testing.T) {
	const event = "BEGIN:VCALENDAR\r\nMETHOD:%\r\nBEGIN:VEVENT\r\nSUMMARY:<b>Lunch</b>\r\nDTSTART:20260302T120000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	for method, want := range map[string]bool{"CANCEL": true, "REQUEST": false} {
		page := pageOf(t, body.Text{Text: []byte("hi"), Invitation: []byte(strings.Replace(event, "%", method, 1))})
		if strings.Contains(page, "Canceled") != want || !strings.Contains(page, "&lt;b&gt;Lunch&lt;/b&gt;") {
			t.Errorf("%s: called off %t is not what it says, or its title is markup: %s", method, want, page)
		}
	}
}

func TestAnInvitationShowsNoMoreThanItsFirstEvents(t *testing.T) {
	event := "BEGIN:VEVENT\r\nSUMMARY:Lunch\r\nDTSTART:20260302T120000Z\r\nEND:VEVENT\r\n"
	page := pageOf(t, body.Text{Text: []byte("hi"), Invitation: []byte("BEGIN:VCALENDAR\r\n" + strings.Repeat(event, maxCards+1) + "END:VCALENDAR\r\n")})
	if n := strings.Count(page, "Lunch"); n != maxCards {
		t.Errorf("%d events show, want %d", n, maxCards)
	}
}

func TestACalendarThatDoesNotReadIsRefused(t *testing.T) {
	if _, err := Source(body.Text{Text: []byte("hi"), Invitation: []byte("no calendar")}, look, time.UTC); err == nil {
		t.Error("a message to show whose calendar does not read is laid out")
	}
}
