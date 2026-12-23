package calendar

import (
	"net/url"
	"strings"

	"github.com/stubbedev/lys/lib/urischeme"
)

// meetingService is a video call service whose join links an event's
// text carries: its name and whether a link's host and path are one.
type meetingService struct {
	name  string
	joins func(host, path string) bool
}

// meetingServices are the services Join opens, in the order a text's
// links are tried against them.
var meetingServices = []meetingService{
	{"Google Meet", func(host, path string) bool { return host == "meet.google.com" && len(path) > 1 }},
	{"Microsoft Teams", func(host, path string) bool {
		switch host {
		case "teams.microsoft.com":
			return strings.HasPrefix(path, "/l/meetup-join/") || strings.HasPrefix(path, "/meet/")
		case "teams.live.com":
			return strings.HasPrefix(path, "/meet/")
		}
		return false
	}},
	{"Zoom", func(host, path string) bool {
		if !hostUnder(host, "zoom.us") && !hostUnder(host, "zoomgov.com") {
			return false
		}
		return strings.HasPrefix(path, "/j/") || strings.HasPrefix(path, "/my/") || strings.HasPrefix(path, "/w/")
	}},
	{"Jitsi Meet", func(host, path string) bool { return host == "meet.jit.si" && len(path) > 1 }},
}

// hostUnder reports whether host is domain or one of its subdomains.
func hostUnder(host, domain string) bool {
	return host == domain || strings.HasSuffix(host, "."+domain)
}

// MeetingLink is a join link and the service it joins.
type MeetingLink struct {
	URL, Service string
}

// MeetingLinkOf is o's join link: the first of a known service in its
// location, its URL, then its description.
func MeetingLinkOf(o Occurrence) (MeetingLink, bool) {
	return findMeetingLink(o.Location, o.URL, o.Description)
}

// linkEnds are what ends a link written in prose: space, and the marks
// that wrap one (<https://…>, "https://…", (https://…)).
const linkEnds = " \t\r\n<>\"'()[]"

// findMeetingLink is the first join link of a known service in texts,
// read in order: an event's location, its URL, its description.
func findMeetingLink(texts ...string) (MeetingLink, bool) {
	for _, text := range texts {
		for rest := text; ; {
			at := strings.Index(rest, urischeme.HTTPS)
			if at < 0 {
				break
			}
			rest = rest[at:]
			end := strings.IndexAny(rest, linkEnds)
			if end < 0 {
				end = len(rest)
			}
			raw := strings.TrimRight(rest[:end], ".,;:!?")
			rest = rest[end:]
			if link, ok := meetingLinkOf(raw); ok {
				return link, true
			}
		}
	}
	return MeetingLink{}, false
}

// meetingLinkOf is raw as a join link, when a known service's.
func meetingLinkOf(raw string) (MeetingLink, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return MeetingLink{}, false
	}
	host := strings.ToLower(u.Hostname())
	for _, s := range meetingServices {
		if s.joins(host, u.Path) {
			return MeetingLink{URL: raw, Service: s.name}, true
		}
	}
	return MeetingLink{}, false
}
