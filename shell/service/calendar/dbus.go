package calendar

import (
	"time"

	"github.com/stubbedev/lys/calendar/meeting"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/calendaripc"
)

// ServeDaemon serves the events of s on conn until release.
func ServeDaemon(conn *dbus.Conn, s *Store) (release func(), err error) {
	return calendaripc.NewDaemon(served{s}).Export(conn)
}

// served is a Store as other processes are shown it.
type served struct{ *Store }

func (s served) Calendars() []calendaripc.Calendar {
	s.mu.Lock()
	defer s.mu.Unlock()
	calendars := make([]calendaripc.Calendar, len(s.sources))
	for i, source := range s.sources {
		calendars[i] = calendaripc.Calendar{Name: s.names[i], Color: source.Color, Folder: source.Dir}
	}
	return calendars
}

func (s served) Between(from, until time.Time) []calendaripc.Event {
	occurrences := s.Store.Between(from, until)
	events := make([]calendaripc.Event, len(occurrences))
	for i, o := range occurrences {
		link := meeting.Of(o.Location, o.URL, o.Description)
		attendees := make([]calendaripc.Attendee, len(o.Attendees))
		for j, a := range o.Attendees {
			attendees[j] = calendaripc.Attendee{Name: a.Name, Address: a.Addr}
		}
		events[i] = calendaripc.Event{
			UID: o.UID, Summary: o.Summary, Start: o.Start, End: o.End, AllDay: o.AllDay,
			Location: o.Location, Description: o.Description, URL: o.URL, MeetingURL: link.URL,
			Attendees: attendees, Calendar: o.Calendar, Color: o.Color, Path: o.Path,
		}
	}
	return events
}
