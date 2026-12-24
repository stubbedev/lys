package calendar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

func TestAnEventWithACallOffersJoinCopyLinkAndOpen(t *testing.T) {
	o := Occurrence{Summary: "Standup", Description: "Join: https://meet.google.com/abc-defg-hij.", Path: "/cal/standup.ics"}
	link := "https://meet.google.com/abc-defg-hij"
	want := []Command{
		{Label: shelllocale.T("calendar-event-join", i18n.Str("service", "Google Meet")), Icon: MeetingIcon, Effect: OpenTarget, Target: link},
		{Label: shelllocale.T("calendar-event-copy-link"), Icon: symbolic.Copy, Effect: CopyTarget, Target: link},
		{Label: shelllocale.T("calendar-event-open-in-app"), Icon: EventIcon, Effect: OpenTarget, Target: o.Path},
	}
	if got := Commands(o); !slices.Equal(got, want) {
		t.Errorf("commands %+v, want %+v", got, want)
	}
}

func TestAnEventWithoutACallOffersOnlyOpen(t *testing.T) {
	o := Occurrence{Summary: "Dentist", Location: "Main St 1", URL: "https://example.org/meet", Path: "/cal/dentist.ics"}
	if got := Commands(o); !slices.Equal(got, []Command{OpenInApp(o)}) {
		t.Errorf("commands %+v, want only Open in Calendar App", got)
	}
}
