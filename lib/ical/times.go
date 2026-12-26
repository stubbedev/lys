package ical

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
)

// zone turns a calendar's local times into moments: a zone of the tz
// database, or one the calendar defines.
type zone interface {
	at(local time.Time) time.Time
}

// tzZone is a zone of the tz database.
type tzZone struct{ loc *time.Location }

func (z tzZone) at(local time.Time) time.Time {
	return time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), local.Second(), 0, z.loc)
}

// definedZone is a zone a calendar defines (VTIMEZONE): its
// observances, each taking over at its onsets.
type definedZone struct{ observances []observance }

// observance is a part of a defined zone's year: the offset it keeps,
// from its first onset, a local time, and, for one that recurs, the
// month and the nth weekday of it (-1 the last) at whose time of day it
// recurs, until its last onset where it ends.
type observance struct {
	offset, before time.Duration
	start          time.Time
	month          time.Month
	nth            int
	weekday        time.Weekday
	recurs         bool
	until          time.Time
}

// onset is the observance's last onset at or before local, in local
// time, false for none.
func (o observance) onset(local time.Time) (time.Time, bool) {
	if !o.recurs {
		return o.start, !o.start.After(local)
	}
	for year := local.Year(); year >= local.Year()-1; year-- {
		at := nthWeekday(year, o.month, o.nth, o.weekday).Add(time.Duration(o.start.Hour())*time.Hour + time.Duration(o.start.Minute())*time.Minute)
		if at.After(local) || at.Before(o.start) || !o.until.IsZero() && at.After(o.until) {
			continue
		}
		return at, true
	}
	return time.Time{}, false
}

// nthWeekday is the nth weekday of month in year (-1 the last), as a
// local time at midnight.
func nthWeekday(year int, month time.Month, nth int, weekday time.Weekday) time.Time {
	if nth < 0 {
		last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC)
		return last.AddDate(0, 0, -((int(last.Weekday()) - int(weekday) + 7) % 7))
	}
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	return first.AddDate(0, 0, (int(weekday)-int(first.Weekday())+7)%7+7*(nth-1))
}

func (z definedZone) at(local time.Time) time.Time {
	var latest time.Time
	offset, found := time.Duration(0), false
	for _, o := range z.observances {
		if at, ok := o.onset(local); ok && (!found || at.After(latest)) {
			latest, offset, found = at, o.offset, true
		}
	}
	if !found && len(z.observances) > 0 {
		offset = z.observances[0].before
	}
	return local.Add(-offset)
}

// definedZones are the zones a calendar defines, by their TZID; a
// definition that does not read is left out.
func definedZones(cal *contentline.Component) map[string]zone {
	zones := map[string]zone{}
	for _, c := range cal.Kids {
		if c.Name != "VTIMEZONE" {
			continue
		}
		var z definedZone
		for _, k := range c.Kids {
			if k.Name != "STANDARD" && k.Name != "DAYLIGHT" {
				continue
			}
			if o, ok := readObservance(k); ok {
				z.observances = append(z.observances, o)
			}
		}
		if id := c.Text("TZID"); id != "" && len(z.observances) > 0 {
			zones[id] = z
		}
	}
	return zones
}

// readObservance reads a zone's observance: its DTSTART, its offsets,
// and the yearly rule it recurs by, false where they do not read.
func readObservance(c *contentline.Component) (observance, bool) {
	start, ok := c.Prop("DTSTART")
	if !ok {
		return observance{}, false
	}
	local, _, ok := localTime(start.Value)
	to, okTo := offsetOf(c.Text("TZOFFSETTO"))
	from, okFrom := offsetOf(c.Text("TZOFFSETFROM"))
	if !ok || !okTo || !okFrom {
		return observance{}, false
	}
	o := observance{offset: to, before: from, start: local}
	rule, ok := c.Prop("RRULE")
	if !ok {
		return o, true
	}
	parts := ruleParts(rule.Value)
	month, err := strconv.Atoi(parts["BYMONTH"])
	nth, weekday, okDay := nthDay(parts["BYDAY"])
	if parts["FREQ"] != "YEARLY" || err != nil || month < 1 || month > 12 || !okDay || nth == 0 {
		return observance{}, false
	}
	o.recurs, o.month, o.nth, o.weekday = true, time.Month(month), nth, weekday
	if u, ok := parts["UNTIL"]; ok {
		if o.until, _, ok = localTime(strings.TrimSuffix(u, "Z")); !ok {
			return observance{}, false
		}
	}
	return o, true
}

// offsetOf reads a UTC offset, ±hhmm or ±hhmmss.
func offsetOf(v string) (time.Duration, bool) {
	if len(v) != 5 && len(v) != 7 || v[0] != '+' && v[0] != '-' {
		return 0, false
	}
	n := make([]int, 0, 3)
	for i := 1; i < len(v); i += 2 {
		d, err := strconv.Atoi(v[i : i+2])
		if err != nil {
			return 0, false
		}
		n = append(n, d)
	}
	if len(n) == 2 {
		n = append(n, 0)
	}
	off := time.Duration(n[0])*time.Hour + time.Duration(n[1])*time.Minute + time.Duration(n[2])*time.Second
	if v[0] == '-' {
		off = -off
	}
	return off, true
}

// localTime reads a date (yyyymmdd), true for a day, or a local date and
// time (yyyymmddThhmmss), as a time in UTC standing for the local time.
func localTime(v string) (time.Time, bool, bool) {
	if t, err := time.Parse("20060102", v); err == nil {
		return t, true, true
	}
	t, err := time.Parse("20060102T150405", v)
	return t, false, err == nil
}

// weekdayOf is the weekday of two letters.
func weekdayOf(letters string) (time.Weekday, bool) {
	at := strings.Index("SUMOTUWETHFRSA", letters)
	return time.Weekday(at / 2), len(letters) == 2 && at >= 0 && at%2 == 0
}

// nthDay reads a BYDAY entry, [±n]WD: its nth (0 for none) and its
// weekday.
func nthDay(v string) (int, time.Weekday, bool) {
	if len(v) < 2 {
		return 0, 0, false
	}
	wd, ok := weekdayOf(v[len(v)-2:])
	if !ok {
		return 0, 0, false
	}
	nth := 0
	if n := v[:len(v)-2]; n != "" {
		var err error
		if nth, err = strconv.Atoi(strings.TrimPrefix(n, "+")); err != nil || nth == 0 || nth < -5 || nth > 5 {
			return 0, 0, false
		}
	}
	return nth, wd, true
}

// ruleParts are a rule's parts by their names.
func ruleParts(rule string) map[string]string {
	parts := map[string]string{}
	for p := range strings.SplitSeq(rule, ";") {
		if k, v, ok := strings.Cut(p, "="); ok {
			parts[strings.ToUpper(k)] = strings.ToUpper(v)
		}
	}
	return parts
}

// times reads a calendar's times: the zones it defines, and the
// reader's, which its floating times are in.
type times struct {
	zones  map[string]zone
	reader *time.Location
}

// Moment is a time of an event: a day, or a moment; the zero Moment is none.
type Moment struct {
	Time time.Time
	Day  bool
}

// moment reads a DTSTART, DTEND or DUE line: a day; a moment in UTC; one
// in the zone its TZID names, of the tz database or as the calendar
// defines it; or a floating time, in the reader's zone, which is also
// where a time of a zone neither knows is taken to be. False for a value
// that is no time.
func (c times) moment(l contentline.Line) (Moment, bool) {
	v := l.Value
	utc := strings.HasSuffix(v, "Z")
	local, day, ok := localTime(strings.TrimSuffix(v, "Z"))
	if !ok {
		return Moment{}, false
	}
	switch {
	case day:
		return Moment{Time: local, Day: true}, true
	case utc:
		return Moment{Time: local}, true
	}
	if id := l.Params["TZID"]; id != "" {
		if z, ok := c.zones[id]; ok {
			return Moment{Time: z.at(local)}, true
		}
		if loc, err := loadZone(id); err == nil {
			return Moment{Time: tzZone{loc}.at(local)}, true
		}
	}
	return Moment{Time: tzZone{c.reader}.at(local)}, true
}

// loadZone is the tz database's zone of a TZID, which may begin with a
// slash; neither empty nor Local, the process's own.
func loadZone(id string) (*time.Location, error) {
	id = strings.TrimPrefix(id, "/")
	if id == "" || id == "Local" {
		return nil, fmt.Errorf("ical: %q names no zone of the tz database", id)
	}
	return time.LoadLocation(id)
}

// duration reads a duration (RFC 5545 3.3.6): [±]P[nW] or
// [±]P[nD][T[nH][nM][nS]].
func duration(v string) (time.Duration, bool) {
	neg := strings.HasPrefix(v, "-")
	v = strings.TrimLeft(v, "+-")
	if !strings.HasPrefix(v, "P") || len(v) < 3 {
		return 0, false
	}
	var d time.Duration
	n, inTime := 0, false
	for _, r := range v[1:] {
		switch {
		case r >= '0' && r <= '9':
			n = n*10 + int(r-'0')
			if n > 1<<20 {
				return 0, false
			}
			continue
		case r == 'T':
			inTime = true
			continue
		case r == 'W' && !inTime:
			d += time.Duration(n) * 7 * 24 * time.Hour
		case r == 'D' && !inTime:
			d += time.Duration(n) * 24 * time.Hour
		case r == 'H' && inTime:
			d += time.Duration(n) * time.Hour
		case r == 'M' && inTime:
			d += time.Duration(n) * time.Minute
		case r == 'S' && inTime:
			d += time.Duration(n) * time.Second
		default:
			return 0, false
		}
		n = 0
	}
	if neg {
		d = -d
	}
	return d, true
}
