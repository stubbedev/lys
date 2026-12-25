package body

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/lib/ical/icaltest"
	"github.com/stubbedev/lys/lib/mediatype"
)

func TestTheCalendarAMessageInvitesWithGoesWithWhatItShows(t *testing.T) {
	text, page := "Content-Type: text/plain\r\n\r\nhello\r\n", "Content-Type: text/html\r\n\r\n<p>hello</p>\r\n"
	sample := string(icaltest.Sample())
	calendar := "Content-Type: text/calendar; charset=utf-8; method=REQUEST\r\n\r\n" + sample
	attached := func(declared string) string {
		return "Content-Type: " + declared + "; name=invite.ics\r\nContent-Disposition: attachment; filename=invite.ics\r\n\r\n" + sample
	}
	for name, c := range map[string]struct {
		raw     string
		invited bool
		notices []Notice
		files   []string
	}{
		"beside text":       {tree("alternative", "a", text, calendar), true, nil, []string{"2 text/calendar "}},
		"beside a page":     {tree("alternative", "a", text, page, calendar), true, nil, []string{"3 text/calendar "}},
		"alone":             {calendar, true, nil, []string{" text/calendar "}},
		"and as a file":     {tree("mixed", "m", tree("alternative", "a", text, page, calendar), attached("application/ics")), true, nil, []string{"2 application/ics invite.ics"}},
		"as a file only":    {tree("mixed", "m", text, attached("text/calendar; method=REQUEST")), true, nil, []string{"2 text/calendar invite.ics"}},
		"a calendar's file": {tree("mixed", "m", text, attached(mediatype.Calendar)), false, nil, []string{"2 text/calendar invite.ics"}},
		"one that is none":  {"Content-Type: text/calendar\r\n\r\nnothing\r\n", false, []Notice{NoticeEmpty}, []string{" text/calendar "}},
		"one of no event":   {"Content-Type: text/calendar\r\n\r\nBEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n", false, []Notice{NoticeEmpty}, []string{" text/calendar "}},
		"one past the limit": {
			tree("alternative", "a", text, calendar+strings.Repeat("X-A:0123456789\r\n", maxInvitation/16)), false, nil, []string{"2 text/calendar "},
		},
	} {
		d, err := Show([]byte(c.raw))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		shown, err := ReadDisplay(d.Message)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var invitation []byte
		var notices []Notice
		switch s := shown.(type) {
		case Markup:
			invitation, notices = s.Invitation, s.Notices
		case Text:
			invitation, notices = s.Invitation, s.Notices
		}
		if (invitation != nil) != c.invited || c.invited && !bytes.Contains(invitation, []byte("SUMMARY:Team meeting")) {
			t.Errorf("%s: it invites with %.80q, want an invitation %t", name, invitation, c.invited)
		}
		if !slices.Equal(notices, c.notices) {
			t.Errorf("%s: the notices %q, want %q", name, notices, c.notices)
		}
		if got := names(d.Attachments); !slices.Equal(got, c.files) {
			t.Errorf("%s: the files %q, want %q", name, got, c.files)
		}
	}
}

func TestAnInvitationStaysWithAMessageWhoseRemotePicturesCome(t *testing.T) {
	const address = "https://example.com/logo.png"
	d, err := Show([]byte(tree("alternative", "a", "Content-Type: text/html\r\n\r\n<p>hello</p><img src=\""+address+"\">\r\n", "Content-Type: text/calendar\r\n\r\n"+string(icaltest.Sample()))))
	if err != nil {
		t.Fatal(err)
	}
	if d, err = d.WithRemote([]Resource{{URL: address, Type: mediatype.PNG, Data: []byte(filemagic.PNG)}}); err != nil {
		t.Fatal(err)
	}
	shown, err := ReadDisplay(d.Message)
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := shown.(Markup); !ok || len(m.Pictures) != 1 || !bytes.Contains(m.Invitation, []byte("SUMMARY:Team meeting")) {
		t.Errorf("the message shows %+v, want its picture and its invitation", shown)
	}
}
