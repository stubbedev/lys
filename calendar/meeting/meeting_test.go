package meeting

import (
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
)

func TestMeetingLinksOfEachServiceAreFound(t *testing.T) {
	for text, want := range map[string]calendarapi.Call{
		"https://meet.google.com/abc-defg-hij":                                               {URL: "https://meet.google.com/abc-defg-hij", Service: "Google Meet"},
		"Click <https://teams.microsoft.com/l/meetup-join/19%3ameeting_X%40thread.v2/0?c=1>": {URL: "https://teams.microsoft.com/l/meetup-join/19%3ameeting_X%40thread.v2/0?c=1", Service: "Microsoft Teams"},
		"https://teams.live.com/meet/9876543210":                                             {URL: "https://teams.live.com/meet/9876543210", Service: "Microsoft Teams"},
		"Zoom: https://us02web.zoom.us/j/81234567890?pwd=abc, passcode 1":                    {URL: "https://us02web.zoom.us/j/81234567890?pwd=abc", Service: "Zoom"},
		"(https://meet.jit.si/OurStandup)":                                                   {URL: "https://meet.jit.si/OurStandup", Service: "Jitsi Meet"},
		"Agenda https://example.org/doc then https://zoom.us/my/ann.":                        {URL: "https://zoom.us/my/ann", Service: "Zoom"},
	} {
		got := Of(text)
		if got != want {
			t.Errorf("%q: %+v, want %+v", text, got, want)
		}
	}
}

func TestTextWithoutAJoinLinkHasNone(t *testing.T) {
	for _, text := range []string{
		"", "Room 4", "https://example.org/meet", "http://meet.google.com/abc-defg-hij", "https://meet.google.com/",
		"https://teams.microsoft.com/v2/", "https://evilzoom.us/j/1", "https://zoom.us/pricing", "https://meet.jit.si/",
	} {
		if got := Of(text); got != (calendarapi.Call{}) {
			t.Errorf("%q: %+v", text, got)
		}
	}
}

func TestTheLocationsLinkIsJoinedBeforeTheDescriptions(t *testing.T) {
	got := Of("https://meet.jit.si/Room", "", "https://meet.google.com/abc-defg-hij")
	if got.Service != "Jitsi Meet" {
		t.Errorf("link %+v", got)
	}
}
