package ical

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
)

// Kind is what a Moment tells of.
type Kind int

// The kinds of moment: an instant, a wall clock's time wherever its reader is,
// and a day of the calendar.
const (
	Instant Kind = iota
	Floating
	Day
)

// Moment is when something is: an instant, in the zone it is kept in; a
// floating time, in its reader's; or a day, at its midnight in UTC. The zero
// Moment is none.
type Moment struct {
	Time time.Time
	Kind Kind
}

// At is the instant t, kept in t's zone.
func At(t time.Time) Moment { return Moment{Time: t} }

// DayOf is the day t is on, in t's zone.
func DayOf(t time.Time) Moment {
	y, m, d := t.Date()
	return Moment{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Kind: Day}
}

// IsZero reports no moment.
func (m Moment) IsZero() bool { return m.Time.IsZero() }

// Equal reports the same instant, floating time or day.
func (m Moment) Equal(n Moment) bool { return m.Kind == n.Kind && m.Time.Equal(n.Time) }

// same reports a moment written as m is: Equal, and kept in the same zone.
func (m Moment) same(n Moment) bool {
	return m.Equal(n) && m.Time.Location().String() == n.Time.Location().String()
}

// On is the day that m is on for a reader in zone.
func (m Moment) On(zone *time.Location) Moment {
	if m.Kind == Day {
		return m
	}
	return DayOf(m.In(zone))
}

// In is when the moment comes for a reader in zone: a day's midnight there, a
// floating time there, or the instant.
func (m Moment) In(zone *time.Location) time.Time {
	if m.Kind == Instant {
		return m.Time.In(zone)
	}
	return atWall(m.wall(), zone)
}

const (
	minuteSeconds = 60
	hourSeconds   = 60 * minuteSeconds
	daySeconds    = 24 * hourSeconds
)

// wall is what a clock in the moment's zone shows, as seconds from the epoch
// shown on it.
func (m Moment) wall() int64 { return wallOf(m.Time) }

func wallOf(t time.Time) int64 {
	_, offset := t.Zone()
	return t.Unix() + int64(offset)
}

// withWall is a moment of m's kind and zone when its clock shows wall.
func (m Moment) withWall(wall int64) Moment {
	if m.Kind == Day {
		return Moment{Time: time.Unix(floorDiv(wall, daySeconds)*daySeconds, 0).UTC(), Kind: Day}
	}
	return Moment{Time: atWall(wall, m.Time.Location()), Kind: m.Kind}
}

// wallIn is what a clock in m's zone shows at n; for a day, the day n is on.
func (m Moment) wallIn(n Moment) int64 {
	wall := n.wall()
	if n.Kind == Instant && m.Kind != Day {
		wall = wallOf(n.Time.In(m.Time.Location()))
	}
	if m.Kind == Day {
		wall = floorDiv(wall, daySeconds) * daySeconds
	}
	return wall
}

// atWall is when a clock in zone shows wall: the first time of two, and, for
// one a change of the clock leaves out, as if it had not changed yet (RFC 5545
// section 3.3.5).
func atWall(wall int64, zone *time.Location) time.Time {
	if zone == time.UTC {
		return time.Unix(wall, 0).UTC()
	}
	before := offsetAt(wall-daySeconds, zone)
	if offsetAt(wall-before, zone) != before {
		if after := offsetAt(wall+daySeconds, zone); offsetAt(wall-after, zone) == after {
			return time.Unix(wall-after, 0).In(zone)
		}
	}
	return time.Unix(wall-before, 0).In(zone)
}

func offsetAt(unix int64, zone *time.Location) int64 {
	_, offset := time.Unix(unix, 0).In(zone).Zone()
	return int64(offset)
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

const (
	dayLayout = "20060102"
	utcSuffix = "Z"
)

var (
	errValue = errors.New("no value of its type")
	// ErrUnknownZone is a time in a zone that neither its calendar nor the tz
	// database has, which is taken to be the reader's.
	ErrUnknownZone = errors.New("unknown time zone")
)

// zones reads a calendar's times: the zones it defines, by their TZID, those it
// names, once each, and the reader's, which its floating times are in.
type zones struct {
	defined map[string]*contentline.Component
	loaded  map[string]*time.Location
	reader  *time.Location
}

func newZones(cal *contentline.Component, reader *time.Location) *zones {
	z := &zones{defined: map[string]*contentline.Component{}, loaded: map[string]*time.Location{}, reader: reader}
	for _, c := range cal.Named(compZone) {
		z.defined[c.Text(propZoneID)] = c
	}
	return z
}

// zone is the zone of a TZID: as the calendar defines it, else as the tz
// database has it; nil for one of neither.
func (z *zones) zone(id string) *time.Location {
	if loc, ok := z.loaded[id]; ok {
		return loc
	}
	var loc *time.Location
	if def, ok := z.defined[id]; ok {
		loc, _ = readZone(def)
	}
	if loc == nil {
		loc = databaseZone(id)
	}
	z.loaded[id] = loc
	return loc
}

// localZone is the name of time.Local, which names no zone to anyone else.
const localZone = "Local"

// LoadZone is the tz database's zone of a name, or else ErrUnknownZone.
func LoadZone(name string) (*time.Location, error) {
	if name == "" || name == localZone {
		return nil, fmt.Errorf("%w: %q", ErrUnknownZone, name)
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnknownZone, err)
	}
	return zone, nil
}

// databaseZone is the tz database's zone of a TZID, which may have before its
// name whose it is (/citadel.org/20210210_1/Europe/Berlin), nil for none.
func databaseZone(id string) *time.Location {
	id = strings.Trim(id, "/")
	for id != "" {
		if loc, err := LoadZone(id); err == nil {
			return loc
		}
		_, id, _ = strings.Cut(id, "/")
	}
	return nil
}

// moment reads a line's value as a time. One in an unknown zone is
// ErrUnknownZone, and the time in the reader's.
func (z *zones) moment(l contentline.Line) (Moment, error) {
	if len(l.Value) == len(dayLayout) {
		t, err := time.Parse(dayLayout, l.Value)
		if err != nil {
			return Moment{}, fmt.Errorf("%s: day %q: %w", l.Name, l.Value, errValue)
		}
		return Moment{Time: t, Kind: Day}, nil
	}
	text, utc := strings.CutSuffix(l.Value, utcSuffix)
	t, err := time.Parse(contentline.DateTimeLayout, text)
	if err != nil {
		return Moment{}, fmt.Errorf("%s: time %q: %w", l.Name, l.Value, errValue)
	}
	id := l.Param(paramZoneID)
	switch {
	case utc:
		return Moment{Time: t}, nil
	case id == "":
		return Moment{Time: atWall(t.Unix(), z.reader), Kind: Floating}, nil
	}
	zone := z.zone(id)
	if zone == nil {
		return Moment{Time: atWall(t.Unix(), z.reader), Kind: Floating}, fmt.Errorf("%s: %w: %s", l.Name, ErrUnknownZone, id)
	}
	return Moment{Time: atWall(t.Unix(), zone)}, nil
}

// text is the moment as a value has it.
func (m Moment) text() string {
	switch {
	case m.Kind == Day:
		return m.Time.Format(dayLayout)
	case m.Kind == Instant && m.Time.Location() == time.UTC:
		return stamp(m.Time)
	}
	return m.Time.Format(contentline.DateTimeLayout)
}

// line is the moment as a line named name.
func (m Moment) line(name string) contentline.Line {
	l := contentline.Line{Name: name, Value: m.text()}
	switch {
	case m.Kind == Day:
		return l.WithParam(contentline.ParamValue, valueDate)
	case m.Kind == Instant && m.Time.Location() != time.UTC:
		return l.WithParam(paramZoneID, m.Time.Location().String())
	}
	return l
}

// stamp is an instant in UTC, as a value has it.
func stamp(t time.Time) string { return t.UTC().Format(contentline.StampLayout) }

// Span is a length of time as calendars have it (RFC 5545 section 3.3.6): days,
// which a change of the clock makes longer or shorter, and time by the clock.
type Span struct {
	Days  int
	Clock time.Duration
}

// After is when the span has passed from t.
func (s Span) After(t time.Time) time.Time { return t.AddDate(0, 0, s.Days).Add(s.Clock) }

// length is the span as time by the clock, its days 24 hours each.
func (s Span) length() time.Duration { return time.Duration(s.Days)*24*time.Hour + s.Clock }

// maxSpanPart bounds a number of a duration.
const maxSpanPart = 1 << 20

// parseSpan reads a duration: [±]P[nW] or [±]P[nD][T[nH][nM][nS]].
func parseSpan(value string) (Span, error) {
	malformed := fmt.Errorf("duration %q: %w", value, errValue)
	rest := strings.TrimPrefix(value, "+")
	sign := 1
	if r, ok := strings.CutPrefix(rest, "-"); ok {
		sign, rest = -1, r
	}
	rest, ok := strings.CutPrefix(rest, "P")
	if !ok || rest == "" || strings.HasSuffix(rest, "T") {
		return Span{}, malformed
	}
	var s Span
	inTime := false
	for rest != "" {
		if r, ok := strings.CutPrefix(rest, "T"); ok && !inTime {
			inTime, rest = true, r
			continue
		}
		digits := len(rest) - len(strings.TrimLeft(rest, "0123456789"))
		if digits == 0 || digits == len(rest) {
			return Span{}, malformed
		}
		n, err := strconv.Atoi(rest[:digits])
		if err != nil || n > maxSpanPart {
			return Span{}, malformed
		}
		switch unit := rest[digits]; {
		case !inTime && unit == 'W':
			s.Days += 7 * n
		case !inTime && unit == 'D':
			s.Days += n
		case inTime && unit == 'H':
			s.Clock += time.Duration(n) * time.Hour
		case inTime && unit == 'M':
			s.Clock += time.Duration(n) * time.Minute
		case inTime && unit == 'S':
			s.Clock += time.Duration(n) * time.Second
		default:
			return Span{}, malformed
		}
		rest = rest[digits+1:]
	}
	return Span{Days: sign * s.Days, Clock: time.Duration(sign) * s.Clock}, nil
}

// text is the span as a value has it. One whose days and time go opposite ways
// is of time alone.
func (s Span) text() string {
	if s.Days < 0 && s.Clock > 0 || s.Days > 0 && s.Clock < 0 {
		s = Span{Clock: s.length()}
	}
	var b strings.Builder
	if s.Days < 0 || s.Clock < 0 {
		s = Span{Days: -s.Days, Clock: -s.Clock}
		b.WriteByte('-')
	}
	b.WriteByte('P')
	if s.Days != 0 {
		fmt.Fprintf(&b, "%dD", s.Days)
	}
	if s.Clock == 0 {
		if s.Days == 0 {
			b.WriteString("T0S")
		}
		return b.String()
	}
	b.WriteByte('T')
	seconds := int64(s.Clock / time.Second)
	for _, u := range []struct {
		seconds int64
		name    byte
	}{{hourSeconds, 'H'}, {minuteSeconds, 'M'}, {1, 'S'}} {
		if n := seconds / u.seconds; n != 0 {
			b.WriteString(strconv.FormatInt(n, 10))
			b.WriteByte(u.name)
		}
		seconds %= u.seconds
	}
	return b.String()
}

// Period is from a moment to another, at which it is over.
type Period struct{ Start, End Moment }

// period reads a period, start/end or start/duration, or a moment alone, a
// period without an end.
func (z *zones) period(l contentline.Line) (Period, error) {
	start, end, parted := strings.Cut(l.Value, "/")
	l.Value = start
	p := Period{}
	var err error
	if p.Start, err = z.moment(l); err != nil || !parted {
		return p, err
	}
	if strings.HasPrefix(strings.TrimLeft(end, "+-"), "P") {
		s, err := parseSpan(end)
		if err != nil {
			return Period{}, err
		}
		p.End = Moment{Time: s.After(p.Start.Time), Kind: p.Start.Kind}
	} else {
		l.Value = end
		if p.End, err = z.moment(l); err != nil {
			return Period{}, err
		}
	}
	if p.End.Time.Before(p.Start.Time) {
		return Period{}, fmt.Errorf("%s: a period that ends before it begins, %q: %w", l.Name, l.Value, errValue)
	}
	return p, nil
}
