package ical

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
)

// observance is a part of a zone a calendar defines (VTIMEZONE's STANDARD or
// DAYLIGHT): the offset it keeps, the one it takes over from, and when it does,
// on the clock of the zone before it.
type observance struct {
	name           string
	summer         bool
	before, offset int64
	start          Moment
	rule           *Rule
	dates          []int64
}

var errZone = errors.New("no zone in a VTIMEZONE")

// readObservance reads one observance. Its times are read as if in UTC, and its
// rule's end, which is in UTC, as its clock has it.
func readObservance(c *contentline.Component) (observance, error) {
	z := newZones(&contentline.Component{}, time.UTC)
	start, ok := c.Prop(propStart)
	if !ok {
		return observance{}, fmt.Errorf("%w: %s without a start", errZone, c.Name)
	}
	o := observance{name: c.Text(propZoneName), summer: c.Name == compDaylight}
	var err error
	if o.start, err = z.moment(contentline.Line{Name: start.Name, Value: start.Value}); err != nil {
		return observance{}, err
	}
	if o.before, err = parseOffset(c.Text(propOffsetFrom)); err != nil {
		return observance{}, err
	}
	if o.offset, err = parseOffset(c.Text(propOffsetTo)); err != nil {
		return observance{}, err
	}
	if l, ok := c.Prop(propRule); ok {
		r, err := ParseRule(l.Value, time.UTC)
		if err != nil {
			return observance{}, err
		}
		if r.Every < Monthly || r.limits()&(limitHour|limitMinute|limitSecond) != 0 {
			return observance{}, fmt.Errorf("%w: it changes by %s", errZone, l.Value)
		}
		if r.Until.Kind == Instant && !r.Until.IsZero() {
			r.Until = Moment{Time: r.Until.Time.Add(time.Duration(o.before) * time.Second), Kind: Floating}
		}
		o.rule = &r
	}
	for _, l := range c.All(propDates) {
		for value := range strings.SplitSeq(l.Value, ",") {
			m, err := z.moment(contentline.Line{Name: l.Name, Value: value})
			if err != nil {
				return observance{}, err
			}
			o.dates = append(o.dates, m.wall())
		}
	}
	return o, nil
}

// endless reports an observance that recurs for ever.
func (o observance) endless() bool {
	return o.rule != nil && o.rule.Count == 0 && o.rule.Until.IsZero()
}

// yearly is the observance's rule as a POSIX zone has it, month, week and
// weekday at a time of day, "" for a rule that is not one weekday of a month
// each year.
func (o observance) yearly() string {
	r := o.rule
	if r == nil || r.Every != Yearly || r.Interval != 1 || len(r.ByMonth) != 1 || len(r.ByDay) != 1 || r.limits() != limitMonth|limitDay {
		return ""
	}
	week := r.ByDay[0].Nth
	if week == -1 {
		week = 5
	} else if week < 1 || week > 4 {
		return ""
	}
	at := o.start.wall() - floorDiv(o.start.wall(), daySeconds)*daySeconds
	return fmt.Sprintf("M%d.%d.%d/%d:%02d:%02d", r.ByMonth[0], week, r.ByDay[0].Day, at/hourSeconds, at%hourSeconds/minuteSeconds, at%minuteSeconds)
}

// A zone's changes are told of from the year 1900, and, for one that no POSIX
// zone says, to the year 2200, at most maxOnsets of them. A byte counts the
// observances of one.
const (
	firstOnset     = -2208988800
	lastOnset      = 7258118400
	maxObservances = 0xfe
	maxOnsets      = 1 << 14
)

// onset is when a zone's observance takes over.
type onset struct {
	at   int64
	kind int
}

// readZone is the zone a VTIMEZONE defines, named by its TZID.
func readZone(def *contentline.Component) (*time.Location, error) {
	var parts []observance
	for _, k := range def.Kids {
		if k.Name != compStandard && k.Name != compDaylight {
			continue
		}
		o, err := readObservance(k)
		if err != nil {
			return nil, err
		}
		parts = append(parts, o)
	}
	if len(parts) == 0 || len(parts) > maxObservances {
		return nil, fmt.Errorf("%w: %s", errZone, def.Text(propZoneID))
	}
	slices.SortStableFunc(parts, func(a, b observance) int { return a.start.Time.Compare(b.start.Time) })
	footer, settled := settledZone(parts)
	var onsets []onset
	for i, o := range parts {
		onsets = append(onsets, onset{o.start.wall() - o.before, i + 1})
		for _, d := range o.dates {
			onsets = append(onsets, onset{d - o.before, i + 1})
		}
		if o.rule == nil {
			continue
		}
		w := newWalk(newPlan(*o.rule, o.start), lastOnset)
		if o.endless() {
			w.limit = settled
		}
		w.seek(firstOnset)
		for wall, ok := w.next(); ok; wall, ok = w.next() {
			onsets = append(onsets, onset{wall - o.before, i + 1})
		}
		if len(onsets) > maxOnsets {
			return nil, fmt.Errorf("%w: %s changes too often", errZone, def.Text(propZoneID))
		}
	}
	slices.SortStableFunc(onsets, func(a, b onset) int { return cmp.Compare(a.at, b.at) })
	return time.LoadLocationFromTZData(def.Text(propZoneID), zoneData(parts, onsets, footer))
}

// settledZone is the POSIX zone of the two observances that take over from each
// other for ever, and when nothing but them is left; "" and lastOnset where
// there are no such two.
func settledZone(parts []observance) (string, int64) {
	var winter, summer *observance
	settled := int64(firstOnset)
	for i := range parts {
		o := &parts[i]
		settled = max(settled, o.start.wall())
		for _, d := range o.dates {
			settled = max(settled, d)
		}
		switch {
		case !o.endless():
			if o.rule == nil {
				continue
			}
			if o.rule.Until.IsZero() {
				return "", lastOnset
			}
			settled = max(settled, o.rule.Until.wall())
		case o.yearly() == "" || o.summer && summer != nil || !o.summer && winter != nil:
			return "", lastOnset
		case o.summer:
			summer = o
		default:
			winter = o
		}
	}
	if winter == nil || summer == nil || winter.offset != summer.before || summer.offset != winter.before {
		return "", lastOnset
	}
	const aYear = 366 * daySeconds
	return posixZone(winter.offset) + posixZone(summer.offset) + "," + summer.yearly() + "," + winter.yearly(), settled + aYear
}

// posixZone is a zone's name and offset as POSIX has them, counted west.
func posixZone(offset int64) string {
	sign := "-"
	if offset < 0 {
		sign, offset = "", -offset
	}
	return fmt.Sprintf("<%s>%s%d:%02d:%02d", offsetText(offset), sign, offset/hourSeconds, offset%hourSeconds/minuteSeconds, offset%minuteSeconds)
}

// zoneData is a zone as the tz database's files have it (RFC 9636): kind 0
// before the first onset, then the observances'.
func zoneData(parts []observance, onsets []onset, footer string) []byte {
	names := []byte{0}
	kinds := binary.BigEndian.AppendUint32(nil, uint32(int32(parts[0].before))) //nolint:gosec // an offset of at most a day
	kinds = append(kinds, 0, 0)
	for _, o := range parts {
		name := cmp.Or(o.name, offsetText(o.offset))
		at := strings.Index(string(names), name+"\x00")
		if at < 0 {
			if at = len(names); at+len(name) > 0xff {
				at = 0
			} else {
				names = append(append(names, name...), 0)
			}
		}
		summer := byte(0)
		if o.summer {
			summer = 1
		}
		kinds = binary.BigEndian.AppendUint32(kinds, uint32(int32(o.offset))) //nolint:gosec // an offset of at most a day
		kinds = append(kinds, summer, byte(at))
	}
	const header = "TZif2\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"
	out := append([]byte(header), make([]byte, 6*4)...)
	out = append(out, header...)
	for _, n := range []int{0, 0, 0, len(onsets), len(parts) + 1, len(names)} {
		out = binary.BigEndian.AppendUint32(out, uint32(n)) //nolint:gosec // counts of what a calendar holds
	}
	for _, o := range onsets {
		out = binary.BigEndian.AppendUint64(out, uint64(o.at)) //nolint:gosec // the two's complement the format has
	}
	for _, o := range onsets {
		out = append(out, byte(o.kind)) //nolint:gosec // at most maxObservances
	}
	out = append(append(out, kinds...), names...)
	return append(out, "\n"+footer+"\n"...)
}

// parseOffset reads an offset from UTC, ±hhmm or ±hhmmss, in seconds.
func parseOffset(v string) (int64, error) {
	malformed := fmt.Errorf("offset %q: %w", v, errValue)
	if len(v) != 5 && len(v) != 7 || v[0] != '+' && v[0] != '-' {
		return 0, malformed
	}
	var offset int64
	for i, unit := 1, int64(hourSeconds); i < len(v); i, unit = i+2, unit/60 {
		n, err := strconv.ParseUint(v[i:i+2], 10, 7)
		if err != nil || n > 59 || i == 1 && n > 23 {
			return 0, malformed
		}
		offset += int64(n) * unit
	}
	if v[0] == '-' {
		offset = -offset
	}
	return offset, nil
}

// offsetText is what parseOffset reads.
func offsetText(offset int64) string {
	sign := '+'
	if offset < 0 {
		sign, offset = '-', -offset
	}
	text := fmt.Sprintf("%c%02d%02d", sign, offset/hourSeconds, offset%hourSeconds/minuteSeconds)
	if s := offset % minuteSeconds; s != 0 {
		text += fmt.Sprintf("%02d", s)
	}
	return text
}

// definedYears is how far past its first use a zone's changes are looked for,
// and ruledYears how many years to the end of those a rule has to tell of to be
// taken for the zone's.
const (
	definedYears = 40
	ruledYears   = 10
)

// clockChange is a change of a zone's clock: when, on the clock before it, and what
// it changes to.
type clockChange struct {
	wall           int64
	before, offset int64
	name           string
	summer         bool
}

func (c clockChange) sameObservance(d clockChange) bool {
	return c.before == d.before && c.offset == d.offset && c.name == d.name && c.summer == d.summer
}

// defineZone is a VTIMEZONE for zone, right from the time first on: the changes
// of its clock since the one that holds then, those of each year by a rule
// where one tells of them all.
func defineZone(zone *time.Location, first time.Time) *contentline.Component {
	first = first.In(zone)
	until := first.AddDate(definedYears, 0, 0)
	changes := changesOf(first, until)
	def := &contentline.Component{Name: compZone, Lines: []contentline.Line{{Name: propZoneID, Value: contentline.Escape(zone.String())}}}
	for len(changes) > 0 {
		head := changes[0]
		var same, rest []clockChange
		for _, c := range changes {
			if c.sameObservance(head) {
				same = append(same, c)
			} else {
				rest = append(rest, c)
			}
		}
		changes = rest
		def.Kids = append(def.Kids, defineObservances(same, until)...)
	}
	return def
}

// changesOf are the changes of the clock of first's zone from the one that holds at first,
// or, of a zone whose clock did not change before, from a year before, to until.
func changesOf(first, until time.Time) []clockChange {
	var out []clockChange
	start, end := first.ZoneBounds()
	if start.IsZero() {
		start = first.AddDate(-1, 0, 0)
	}
	for at := start; !at.IsZero() && at.Before(until); {
		name, offset := at.Zone()
		last := at.Add(-time.Second)
		had, before := last.Zone()
		// The tz database's rules have a bound at each end of a year too.
		if len(out) == 0 || had != name || before != offset || last.IsDST() != at.IsDST() {
			out = append(out, clockChange{wall: at.Unix() + int64(before), before: int64(before), offset: int64(offset), name: name, summer: at.IsDST()})
		}
		at = end
		if !at.IsZero() {
			_, end = at.ZoneBounds()
		}
	}
	return out
}

// defineObservances are the observances that tell of changes, all alike but
// for when: those that go on to until, once a year, by a rule, and the ones
// before by their dates.
func defineObservances(changes []clockChange, until time.Time) []*contentline.Component {
	at := func(i int) time.Time { return time.Unix(changes[i].wall, 0).UTC() }
	last := at(len(changes) - 1)
	rule, ruled := Repeat(Yearly), len(changes)
	for _, nth := range [...]func(time.Time) int{nthOfMonth, nthFromEnd} {
		from := len(changes) - 1
		for ; from > 0; from-- {
			t := at(from - 1)
			if t.Year() != at(from).Year()-1 || t.Month() != last.Month() || t.Weekday() != last.Weekday() || nth(t) != nth(last) || t.Format(contentline.DateTimeLayout)[len(dayLayout):] != last.Format(contentline.DateTimeLayout)[len(dayLayout):] {
				break
			}
		}
		if from < ruled {
			ruled = from
			rule.ByMonth, rule.ByDay = []time.Month{last.Month()}, []WeekdayNum{{Nth: nth(last), Day: last.Weekday()}}
		}
	}
	if len(changes)-ruled < ruledYears || last.Before(until.AddDate(-1, 0, -7)) {
		ruled = len(changes)
	}
	var out []*contentline.Component
	if ruled > 0 {
		c := changes[0].define()
		for _, d := range changes[1:ruled] {
			c.Lines = append(c.Lines, floatingAt(d.wall).line(propDates))
		}
		out = append(out, c)
	}
	if ruled < len(changes) {
		c := changes[ruled].define()
		c.Lines = append(c.Lines, contentline.Line{Name: propRule, Value: rule.String()})
		out = append(out, c)
	}
	return out
}

func floatingAt(wall int64) Moment { return Moment{Time: time.Unix(wall, 0).UTC(), Kind: Floating} }

func (c clockChange) define() *contentline.Component {
	out := &contentline.Component{Name: compStandard}
	if c.summer {
		out.Name = compDaylight
	}
	out.Lines = []contentline.Line{
		floatingAt(c.wall).line(propStart),
		{Name: propOffsetFrom, Value: offsetText(c.before)},
		{Name: propOffsetTo, Value: offsetText(c.offset)},
		{Name: propZoneName, Value: contentline.Escape(c.name)},
	}
	return out
}

// nthOfMonth is which of its weekday t is in its month, and nthFromEnd which
// from the last, -1.
func nthOfMonth(t time.Time) int { return (t.Day()-1)/7 + 1 }

func nthFromEnd(t time.Time) int {
	return -((daysIn(t.Year(), t.Month())-t.Day())/7 + 1)
}

func daysIn(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}
