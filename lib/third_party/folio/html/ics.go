package html

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"
)

// icsDepth bounds how deep a calendar's components nest, and
// icsComponents how many it holds.
const (
	icsDepth      = 8
	icsComponents = 1 << 14
)

// isCalendar reports the head of an iCalendar file (RFC 5545), an .ics
// file: its first line begins its calendar.
func isCalendar(b []byte) bool {
	b = bytes.TrimLeft(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), " \t\r\n")
	return len(b) >= 15 && bytes.EqualFold(b[:15], []byte("BEGIN:VCALENDAR"))
}

// icsLine is a content line of a calendar: its name, in capitals, its
// parameters, by their names in capitals, and its value.
type icsLine struct {
	name   string
	params map[string]string
	value  string
}

// icsComponent is a component of a calendar: its name, in capitals, its
// lines and the components in it.
type icsComponent struct {
	name  string
	lines []icsLine
	kids  []*icsComponent
}

// prop is the component's first line named name, false for none.
func (c *icsComponent) prop(name string) (icsLine, bool) {
	for _, l := range c.lines {
		if l.name == name {
			return l, true
		}
	}
	return icsLine{}, false
}

// text is the text value of the component's first line named name, its
// escapes undone, "" for none.
func (c *icsComponent) text(name string) string {
	l, _ := c.prop(name)
	return icsText(l.value)
}

// parseCalendar reads a calendar's components: its lines unfolded,
// each component closed by its END, or by the END of one around it, or
// by the end of the file. A line that is no content line is skipped.
func parseCalendar(b []byte) (*icsComponent, error) {
	root := &icsComponent{}
	stack := []*icsComponent{root}
	count := 0
	for _, raw := range icsUnfolded(b) {
		l, ok := icsParseLine(raw)
		if !ok {
			continue
		}
		top := stack[len(stack)-1]
		switch l.name {
		case "BEGIN":
			count++
			if count > icsComponents || len(stack) > icsDepth {
				return nil, fmt.Errorf("%w: a calendar of more than %d components, or nested deeper than %d", ErrUnsupported, icsComponents, icsDepth)
			}
			c := &icsComponent{name: strings.ToUpper(l.value)}
			top.kids = append(top.kids, c)
			stack = append(stack, c)
		case "END":
			name := strings.ToUpper(l.value)
			if i := slices.IndexFunc(stack[1:], func(c *icsComponent) bool { return c.name == name }); i >= 0 {
				stack = stack[:i+1]
			}
		default:
			top.lines = append(top.lines, l)
		}
	}
	cal := slices.IndexFunc(root.kids, func(c *icsComponent) bool { return c.name == "VCALENDAR" })
	if cal < 0 {
		return nil, fmt.Errorf("%w: no calendar in an iCalendar file", ErrInvalid)
	}
	return root.kids[cal], nil
}

// icsUnfolded are a calendar's logical lines: a line beginning with a
// space or a tab continues the one before it.
func icsUnfolded(b []byte) []string {
	var lines []string
	for raw := range strings.Lines(string(b)) {
		raw = strings.TrimRight(raw, "\r\n")
		if raw != "" && (raw[0] == ' ' || raw[0] == '\t') && len(lines) > 0 {
			lines[len(lines)-1] += raw[1:]
			continue
		}
		lines = append(lines, raw)
	}
	return lines
}

// icsParseLine reads a content line, name;param=value;...:value, a
// parameter's value quoted where it holds a colon, semicolon or comma;
// false for a line that is none.
func icsParseLine(s string) (icsLine, bool) {
	end := strings.IndexAny(s, ";:")
	if end <= 0 {
		return icsLine{}, false
	}
	l := icsLine{name: strings.ToUpper(s[:end]), params: map[string]string{}}
	for s = s[end:]; s != "" && s[0] == ';'; {
		s = s[1:]
		eq := strings.IndexByte(s, '=')
		if eq <= 0 {
			return icsLine{}, false
		}
		key := strings.ToUpper(s[:eq])
		s = s[eq+1:]
		var val string
		if s != "" && s[0] == '"' {
			q := strings.IndexByte(s[1:], '"')
			if q < 0 {
				return icsLine{}, false
			}
			val, s = s[1:q+1], s[q+2:]
		} else {
			stop := strings.IndexAny(s, ";:")
			if stop < 0 {
				return icsLine{}, false
			}
			val, s = s[:stop], s[stop:]
		}
		l.params[key] = val
	}
	if s == "" || s[0] != ':' {
		return icsLine{}, false
	}
	l.value = s[1:]
	return l, true
}

// icsText is a text value with its escapes (\n, \N, \, \; \\) undone.
func icsText(v string) string {
	if !strings.Contains(v, `\`) {
		return v
	}
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] != '\\' || i+1 == len(v) {
			b.WriteByte(v[i])
			continue
		}
		i++
		switch v[i] {
		case 'n', 'N':
			b.WriteByte('\n')
		default:
			b.WriteByte(v[i])
		}
	}
	return b.String()
}

// icsZone turns a calendar's local times into moments: a zone of the tz
// database, or one the calendar defines.
type icsZone interface {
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
func definedZones(cal *icsComponent) map[string]icsZone {
	zones := map[string]icsZone{}
	for _, c := range cal.kids {
		if c.name != "VTIMEZONE" {
			continue
		}
		var z definedZone
		for _, k := range c.kids {
			if k.name != "STANDARD" && k.name != "DAYLIGHT" {
				continue
			}
			if o, ok := readObservance(k); ok {
				z.observances = append(z.observances, o)
			}
		}
		if id := c.text("TZID"); id != "" && len(z.observances) > 0 {
			zones[id] = z
		}
	}
	return zones
}

// readObservance reads a zone's observance: its DTSTART, its offsets,
// and the yearly rule it recurs by, false where they do not read.
func readObservance(c *icsComponent) (observance, bool) {
	start, ok := c.prop("DTSTART")
	if !ok {
		return observance{}, false
	}
	local, _, ok := icsLocal(start.value)
	to, okTo := icsOffset(c.text("TZOFFSETTO"))
	from, okFrom := icsOffset(c.text("TZOFFSETFROM"))
	if !ok || !okTo || !okFrom {
		return observance{}, false
	}
	o := observance{offset: to, before: from, start: local}
	rule, ok := c.prop("RRULE")
	if !ok {
		return o, true
	}
	parts := icsRuleParts(rule.value)
	month, err := strconv.Atoi(parts["BYMONTH"])
	nth, weekday, okDay := icsNthDay(parts["BYDAY"])
	if parts["FREQ"] != "YEARLY" || err != nil || month < 1 || month > 12 || !okDay || nth == 0 {
		return observance{}, false
	}
	o.recurs, o.month, o.nth, o.weekday = true, time.Month(month), nth, weekday
	if u, ok := parts["UNTIL"]; ok {
		if until, _, ok := icsLocal(strings.TrimSuffix(u, "Z")); ok {
			o.until = until
		}
	}
	return o, true
}

// icsOffset reads a UTC offset, ±hhmm or ±hhmmss.
func icsOffset(v string) (time.Duration, bool) {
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

// icsLocal reads a date (yyyymmdd), true for a day, or a local date and
// time (yyyymmddThhmmss), as a time in UTC standing for the local time.
func icsLocal(v string) (time.Time, bool, bool) {
	if t, err := time.Parse("20060102", v); err == nil {
		return t, true, true
	}
	t, err := time.Parse("20060102T150405", v)
	return t, false, err == nil
}

// icsWeekdays are the weekdays by their two letters.
var icsWeekdays = map[string]time.Weekday{"SU": time.Sunday, "MO": time.Monday, "TU": time.Tuesday, "WE": time.Wednesday, "TH": time.Thursday, "FR": time.Friday, "SA": time.Saturday}

// icsNthDay reads a BYDAY entry, [±n]WD: its nth (0 for none) and its
// weekday.
func icsNthDay(v string) (int, time.Weekday, bool) {
	if len(v) < 2 {
		return 0, 0, false
	}
	wd, ok := icsWeekdays[v[len(v)-2:]]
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

// icsRuleParts are a rule's parts by their names.
func icsRuleParts(rule string) map[string]string {
	parts := map[string]string{}
	for p := range strings.SplitSeq(rule, ";") {
		if k, v, ok := strings.Cut(p, "="); ok {
			parts[strings.ToUpper(k)] = strings.ToUpper(v)
		}
	}
	return parts
}

// calendar reads a calendar's times: the zones it defines, and the
// reader's, which its floating times are in.
type calendar struct {
	zones  map[string]icsZone
	reader *time.Location
}

// icsMoment is a time of an event: a day, or a moment.
type icsMoment struct {
	t   time.Time
	day bool
}

// moment reads a DTSTART, DTEND or DUE line: a day; a moment in UTC; one
// in the zone its TZID names, of the tz database or as the calendar
// defines it; or a floating time, in the reader's zone, which is also
// where a time of a zone neither knows is taken to be. False for a value
// that is no time.
func (c calendar) moment(l icsLine) (icsMoment, bool) {
	v := l.value
	utc := strings.HasSuffix(v, "Z")
	local, day, ok := icsLocal(strings.TrimSuffix(v, "Z"))
	if !ok {
		return icsMoment{}, false
	}
	switch {
	case day:
		return icsMoment{t: local, day: true}, true
	case utc:
		return icsMoment{t: local}, true
	}
	if id := l.params["TZID"]; id != "" {
		if z, ok := c.zones[id]; ok {
			return icsMoment{t: z.at(local)}, true
		}
		if loc, err := loadZone(id); err == nil {
			return icsMoment{t: tzZone{loc}.at(local)}, true
		}
	}
	return icsMoment{t: tzZone{c.reader}.at(local)}, true
}

// loadZone is the tz database's zone of a TZID, which may begin with a
// slash; neither empty nor Local, the process's own.
func loadZone(id string) (*time.Location, error) {
	id = strings.TrimPrefix(id, "/")
	if id == "" || id == "Local" {
		return nil, fmt.Errorf("html: %q names no zone of the tz database", id)
	}
	return time.LoadLocation(id)
}

// icsDuration reads a duration (RFC 5545 3.3.6): [±]P[nW] or
// [±]P[nD][T[nH][nM][nS]].
func icsDuration(v string) (time.Duration, bool) {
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

// recurrence reads an event's rule (RRULE): what Recurrence says of
// it, RepeatsCustom for a rule that says more.
func (c calendar) recurrence(rule string) Recurrence {
	r := Recurrence{Rule: rule, Interval: 1}
	parts := icsRuleParts(rule)
	every := map[string]Frequency{"DAILY": RepeatsDaily, "WEEKLY": RepeatsWeekly, "MONTHLY": RepeatsMonthly, "YEARLY": RepeatsYearly}[parts["FREQ"]]
	custom := func() Recurrence { return Recurrence{Rule: rule, Every: RepeatsCustom} }
	if every == RepeatsCustom {
		return custom()
	}
	r.Every = every
	for k, v := range parts {
		var err error
		switch k {
		case "FREQ", "WKST":
		case "INTERVAL":
			if r.Interval, err = strconv.Atoi(v); err != nil || r.Interval < 1 {
				return custom()
			}
		case "COUNT":
			if r.Count, err = strconv.Atoi(v); err != nil || r.Count < 1 {
				return custom()
			}
		case "UNTIL":
			m, ok := c.moment(icsLine{value: v})
			if !ok {
				return custom()
			}
			r.Until, r.UntilDay = m.t, m.day
		case "BYDAY":
			for d := range strings.SplitSeq(v, ",") {
				nth, wd, ok := icsNthDay(d)
				if !ok {
					return custom()
				}
				r.Weekdays = append(r.Weekdays, wd)
				r.Nth = nth
			}
			if every == RepeatsWeekly && r.Nth != 0 || every == RepeatsMonthly && (len(r.Weekdays) != 1 || r.Nth == 0) || every == RepeatsDaily || every == RepeatsYearly {
				return custom()
			}
		case "BYMONTHDAY":
			if every != RepeatsMonthly {
				return custom()
			}
			if r.MonthDay, err = strconv.Atoi(v); err != nil || r.MonthDay < 1 || r.MonthDay > 31 {
				return custom()
			}
		case "BYMONTH":
			if every != RepeatsYearly || strings.Contains(v, ",") {
				return custom()
			}
		default:
			return custom()
		}
	}
	if r.Count > 0 && !r.Until.IsZero() || r.MonthDay != 0 && len(r.Weekdays) > 0 {
		return custom()
	}
	slices.Sort(r.Weekdays)
	return r
}

// event is what a calendar's event shows: its summary, when it is,
// where, how it repeats, who organises it and who attends, what it
// says and where it links.
type event struct {
	summary, location, description, url string
	start, end                          icsMoment
	hasStart, hasEnd                    bool
	repeat                              *Recurrence
	organizer                           *icsLine
	attendees                           []icsLine
}

// readEvent reads a calendar's event.
func (c calendar) readEvent(e *icsComponent) event {
	ev := event{summary: e.text("SUMMARY"), location: e.text("LOCATION"), description: e.text("DESCRIPTION"), url: e.text("URL")}
	if l, ok := e.prop("DTSTART"); ok {
		ev.start, ev.hasStart = c.moment(l)
	}
	if l, ok := e.prop("DTEND"); ok {
		ev.end, ev.hasEnd = c.moment(l)
	} else if l, ok := e.prop("DURATION"); ok && ev.hasStart {
		if d, ok := icsDuration(l.value); ok && d >= 0 {
			ev.end, ev.hasEnd = icsMoment{t: ev.start.t.Add(d), day: ev.start.day && d%(24*time.Hour) == 0}, true
		}
	}
	if l, ok := e.prop("RRULE"); ok {
		r := c.recurrence(l.value)
		ev.repeat = &r
	}
	if l, ok := e.prop("ORGANIZER"); ok {
		ev.organizer = &l
	}
	for _, l := range e.lines {
		if l.name == "ATTENDEE" {
			ev.attendees = append(ev.attendees, l)
		}
	}
	return ev
}

// openCalendar reads an iCalendar file: one page of its events, by
// when they start, each its summary, when it is in the reader's zone (a
// day, or a moment taken from the zone its time names, of the tz
// database or as the calendar defines it), where, how it repeats in
// words, its organizer and attendees as mailto: links, its description
// with the links it writes out made links, and its address. Its labels,
// times and repeats are o's.
func openCalendar(r io.ReaderAt, size int64, o Options) (*Document, error) {
	b, err := readAll(r, size)
	if err != nil {
		return nil, err
	}
	cal, err := parseCalendar(b)
	if err != nil {
		return nil, err
	}
	c := calendar{zones: definedZones(cal), reader: o.Zone}
	var events []event
	for _, k := range cal.kids {
		if k.name == "VEVENT" {
			events = append(events, c.readEvent(k))
		}
	}
	slices.SortStableFunc(events, func(a, b event) int { return a.start.t.Compare(b.start.t) })
	title := cal.text("X-WR-CALNAME")
	if title == "" && len(events) > 0 {
		title = events[0].summary
	}
	page := calendarPage(title, events, o)
	item := Item{Path: htmlPath, Type: "text/html", Linear: true}
	d := &Document{kind: KindCalendar, spine: []Item{item}, manifest: []Item{item}}
	d.meta.Title = title
	d.read = func(p string) ([]byte, error) {
		if p == htmlPath {
			return page, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	return d, nil
}

// calendarPage is the markup of a calendar's events.
func calendarPage(title string, events []event, o Options) []byte {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>` + xhtml.EscapeString(title) + `</title></head><body>`)
	for i, ev := range events {
		style := mailBox
		if i > 0 {
			style += ";border-top:1px solid #c8c8c8;padding-top:12px;margin-top:12px"
		}
		b.WriteString(`<div style="` + style + `"><div style="font-size:17px;font-weight:bold;margin-bottom:6px">` + xhtml.EscapeString(ev.summary) + "</div>")
		row := func(l Label, markup string) {
			if markup != "" {
				b.WriteString(`<div><b>` + xhtml.EscapeString(o.Words.Label(l)) + `</b> ` + markup + "</div>")
			}
		}
		if ev.hasStart {
			row(LabelWhen, xhtml.EscapeString(when(ev, o)))
		}
		row(LabelLocation, linkedText(ev.location))
		if ev.repeat != nil {
			row(LabelRepeats, xhtml.EscapeString(o.Words.Repeats(*ev.repeat, o.Zone)))
		}
		if ev.organizer != nil {
			row(LabelOrganizer, personMarkup(*ev.organizer))
		}
		people := make([]string, len(ev.attendees))
		for i, a := range ev.attendees {
			people[i] = personMarkup(a)
		}
		row(LabelAttendees, strings.Join(people, ", "))
		if ev.description != "" {
			b.WriteString(`<pre style="white-space:pre-wrap;font-family:sans-serif;font-size:13px;margin:8px 0 0">` + linkedText(ev.description) + "</pre>")
		}
		if ev.url != "" {
			b.WriteString(`<div style="margin-top:6px"><a href="` + xhtml.EscapeString(ev.url) + `">` + xhtml.EscapeString(ev.url) + "</a></div>")
		}
		b.WriteString("</div>")
	}
	b.WriteString("</body></html>")
	return []byte(b.String())
}

// when says when an event is, in the reader's zone: a day, or the days
// from its first to its last; a moment, to the time it ends that day, or
// to the moment it ends another.
func when(ev event, o Options) string {
	if ev.start.day {
		if !ev.hasEnd || !ev.end.day {
			return o.Words.Date(ev.start.t)
		}
		last := ev.end.t.AddDate(0, 0, -1)
		if !last.After(ev.start.t) {
			return o.Words.Date(ev.start.t)
		}
		return o.Words.Date(ev.start.t) + " – " + o.Words.Date(last)
	}
	start := ev.start.t.In(o.Zone)
	if !ev.hasEnd || ev.end.day || !ev.end.t.After(ev.start.t) {
		return o.Words.DateTime(start)
	}
	end := ev.end.t.In(o.Zone)
	if y, m, d := end.Date(); y == start.Year() && m == start.Month() && d == start.Day() {
		return o.Words.DateTime(start) + " – " + o.Words.Time(end)
	}
	return o.Words.DateTime(start) + " – " + o.Words.DateTime(end)
}

// personMarkup is an organizer or attendee: their name (CN), or their
// address, a link to it where it is a mailto: address, the scheme in
// any case.
func personMarkup(l icsLine) string {
	const scheme = "mailto:"
	address := strings.TrimSpace(l.value)
	mail := len(address) >= len(scheme) && strings.EqualFold(address[:len(scheme)], scheme)
	if mail {
		address = address[len(scheme):]
	}
	name := xhtml.EscapeString(cmp.Or(strings.TrimSpace(l.params["CN"]), address))
	if !mail {
		return name
	}
	return `<a href="` + xhtml.EscapeString(scheme+address) + `">` + name + "</a>"
}
