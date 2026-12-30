package calendarapi

import (
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/ical"
)

// MomentKind is what a Moment tells of, "" for none.
type MomentKind string

const (
	NoMoment MomentKind = ""
	Instant  MomentKind = "instant"
	Floating MomentKind = "clock-time"
	Day      MomentKind = "day"
)

// Moment is an ical.Moment on the bus: an instant and the zone it is kept in,
// or what a clock shows, for a day its midnight, as seconds since 1970 where
// that clock is UTC's. An instant of no Zone is kept in the one lys-calendar's
// machine is in.
type Moment struct {
	Kind    MomentKind
	Seconds int64
	Zone    string
}

// MomentOf is m on the bus.
func MomentOf(m ical.Moment) Moment {
	if m.IsZero() {
		return Moment{}
	}
	_, offset := m.Time.Zone()
	switch m.Kind {
	case ical.Day:
		return Moment{Kind: Day, Seconds: m.Time.Unix()}
	case ical.Floating:
		return Moment{Kind: Floating, Seconds: m.Time.Unix() + int64(offset)}
	default:
		zone := m.Time.Location()
		if zone == time.Local {
			return Moment{Kind: Instant, Seconds: m.Time.Unix()}
		}
		return Moment{Kind: Instant, Seconds: m.Time.Unix(), Zone: zone.String()}
	}
}

// At is the instant t, kept in t's zone.
func At(t time.Time) Moment { return MomentOf(ical.At(t)) }

// DayOf is the day t is on, in t's zone.
func DayOf(t time.Time) Moment { return MomentOf(ical.DayOf(t)) }

func (m Moment) IsZero() bool { return m.Kind == NoMoment }

// Parse is the moment that m is, a floating one, and one of no zone, in reader. A zone the tz
// database does not have is ical.ErrUnknownZone.
func (m Moment) Parse(reader *time.Location) (ical.Moment, error) {
	at := time.Unix(m.Seconds, 0).UTC()
	switch m.Kind {
	case NoMoment:
		return ical.Moment{}, nil
	case Day:
		return ical.DayOf(at), nil
	case Floating:
		return ical.Moment{Time: (ical.Moment{Time: at, Kind: ical.Floating}).In(reader), Kind: ical.Floating}, nil
	case Instant:
		if m.Zone == "" {
			return ical.At(at.In(reader)), nil
		}
		zone, err := ical.LoadZone(m.Zone)
		if err != nil {
			return ical.Moment{}, err
		}
		return ical.At(at.In(zone)), nil
	default:
		return ical.Moment{}, fmt.Errorf("a moment of the kind %q, which there is none of", m.Kind)
	}
}

// In is when the moment comes for a reader in zone, zero for none.
func (m Moment) In(zone *time.Location) time.Time {
	at := time.Unix(m.Seconds, 0)
	switch m.Kind {
	case NoMoment:
		return time.Time{}
	case Instant:
		return at.In(zone)
	default:
		return ical.Moment{Time: at.UTC(), Kind: ical.Floating}.In(zone)
	}
}

// At is t kept as m is: what floats goes on floating, and an instant stays in
// its zone.
func (m Moment) At(t time.Time) Moment {
	if m.Kind == Floating {
		_, offset := t.Zone()
		return Moment{Kind: Floating, Seconds: t.Unix() + int64(offset)}
	}
	return Moment{Kind: Instant, Seconds: t.Unix(), Zone: m.Zone}
}

// OnDay is m on the date of day, at the time that it has in zone if it has one.
func (m Moment) OnDay(day time.Time, zone *time.Location) Moment {
	if m.IsZero() || m.Kind == Day {
		return DayOf(day)
	}
	at := m.In(zone)
	return m.At(time.Date(day.Year(), day.Month(), day.Day(), at.Hour(), at.Minute(), 0, 0, zone))
}
