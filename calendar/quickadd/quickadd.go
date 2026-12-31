// Package quickadd reads an event or a todo from the words somebody writes it
// in: "lunch with Ana friday 12:30 at Noma".
package quickadd

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/foldtext"
	"github.com/stubbedev/lys/lib/ical"
)

// Entry is what was read. What was not said is zero: one with no Start is of no
// day.
type Entry struct {
	Summary, Location string
	// Start is a day where no time was said, and End is over then.
	Start, End calendarapi.Moment
	// Rule is how it repeats, "" for not.
	Rule string
	// Priority is that of "!!!", 1, to "!", 9, 0 for none.
	Priority int64
	// List is the one of Reader.Among that was named after a #, "" for none, and
	// Categories are the other words that began with one.
	List       calendarapi.CalendarID
	Categories []string
	// Said are the words that all but the summary was read from, in order.
	Said []Said
}

// Meaning is what words of an entry are about.
type Meaning uint8

const (
	// OfWhen is a day, a time or how long it is.
	OfWhen Meaning = iota
	OfRepeat
	OfPriority
	OfCategory
	OfList
	OfPlace
)

// Said are words of a text, the bytes of it from From to To, and what they are
// about.
type Said struct {
	Meaning  Meaning
	From, To int
}

// UsualLength is how long an event lasts that nobody said the end of.
const UsualLength = time.Hour

// Event is the entry as an event, UsualLength long where nobody said its end, and
// of today where nobody said its day.
func (e Entry) Event(now time.Time) calendarapi.Event {
	out := calendarapi.Event{Summary: e.Summary, Location: e.Location, Start: e.Start, End: e.End, Rule: e.Rule, Categories: e.Categories}
	if out.Start.IsZero() {
		out.Start = calendarapi.DayOf(now)
	}
	if !out.End.IsZero() {
		return out
	}
	if out.Start.Kind == calendarapi.Day {
		out.End = calendarapi.DayOf(out.Start.In(now.Location()).AddDate(0, 0, 1))
	} else {
		out.End = calendarapi.At(out.Start.In(now.Location()).Add(UsualLength))
	}
	return out
}

// Todo is the entry as a todo, due when it was said to be.
func (e Entry) Todo() calendarapi.Todo {
	return calendarapi.Todo{Summary: e.Summary, Location: e.Location, Due: e.Start, Rule: e.Rule, Priority: e.Priority, Categories: e.Categories}
}

// Reader reads one language.
type Reader struct {
	words   words
	phrases map[string]sense
	longest int
	// literal are the phrases that say nothing but themselves.
	literal []string
	// lists are the lists by their names without what is no letter or digit.
	lists map[string]calendarapi.CalendarID
}

// Among is the reader that knows lists by what they are called, which a word
// after a # may name: #homeoffice is Home Office. Of two called the same it is the
// first.
func (r Reader) Among(lists []calendarapi.Calendar) Reader {
	r.lists = make(map[string]calendarapi.CalendarID, len(lists))
	for _, list := range lists {
		key := letters(list.Look.Name)
		if _, taken := r.lists[key]; key != "" && !taken {
			r.lists[key] = list.ID
		}
	}
	return r
}

func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, plain(s))
}

// Literally is the reader that takes phrases for nothing but what they are
// called, such as "march" in the name of a book.
func (r Reader) Literally(phrases ...string) Reader {
	literal := make([]string, len(phrases))
	for i, phrase := range phrases {
		literal[i] = plainly(tokens(phrase))
	}
	r.literal = slices.Concat(r.literal, literal)
	return r
}

// plainly is text as phrases are compared.
func plainly(text []token) string {
	var b strings.Builder
	for i, t := range text {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(t.plain)
	}
	return b.String()
}

// For is the reader of a locale, such as de or en-US, and that of English for
// one of a language it does not know.
func For(locale string) Reader {
	name, _, _ := strings.Cut(strings.ReplaceAll(locale, "_", "-"), "-")
	w, ok := languages(strings.ToLower(name))
	if !ok {
		w, _ = languages("en")
	}
	return newReader(w)
}

// role is what a word may say, several of them for most.
type role uint32

const (
	today role = 1 << iota
	next
	at
	on
	from
	to
	in
	lasting
	place
	of
	and
	every
	half
	clock
	am
	pm
	noon
	allDay
	untilDay
	weekday
	short
	month
	number
	unit
	workday
	often
	part
	partOfToday
	urgency
)

// sense is all that a phrase may say.
type sense struct {
	roles role
	// days is how far a day of today is off.
	days int
	// weekday, month, number, unit, often and part are what those roles say:
	// part is the hour that a part of the day begins at for who says no other,
	// and noon the hour that it is.
	weekday, month, number, part, noon int
	unit, often                        ical.Frequency
	priority                           int64
}

// marks are the priorities of RFC 5545 from the most urgent on, as every
// language writes them.
var marks = [...]struct {
	text     string
	priority int64
}{{"!!!", 1}, {"!!", 5}, {"!", 9}}

func newReader(w words) Reader {
	r := Reader{words: w, phrases: map[string]sense{}}
	put := func(alternatives string, roles role, set func(*sense)) {
		for phrase := range strings.SplitSeq(alternatives, "|") {
			if phrase == "" {
				continue
			}
			s := r.phrases[phrase]
			s.roles |= roles
			if set != nil {
				set(&s)
			}
			r.phrases[phrase] = s
			r.longest = max(r.longest, strings.Count(phrase, " ")+1)
		}
	}
	each := func(members string, roles role, set func(*sense, int)) {
		i := 0
		for alternatives := range strings.SplitSeq(members, ",") {
			put(alternatives, roles, func(s *sense) { set(s, i) })
			i++
		}
	}
	each(w.weekdays, weekday, func(s *sense, i int) { s.weekday = i })
	each(w.weekdaysShort, weekday|short, func(s *sense, i int) { s.weekday = i })
	each(w.months, month, func(s *sense, i int) { s.month = i + 1 })
	each(w.numbers, number, func(s *sense, i int) { s.number = i + 1 })
	each(w.urgencies, urgency, func(s *sense, i int) { s.priority = marks[i].priority })
	for _, m := range marks {
		put(m.text, urgency, func(s *sense) { s.priority = m.priority })
	}
	for i, phrases := range [...]string{w.today, w.tomorrow, w.dayAfter} {
		put(phrases, today, func(s *sense) { s.days = i })
	}
	for _, simple := range [...]struct {
		phrases string
		role    role
	}{
		{w.next, next},
		{w.at, at},
		{w.on, on},
		{w.from, from},
		{w.to, to},
		{w.in, in},
		{w.forTime, lasting},
		{w.place, place},
		{w.of, of},
		{w.every, every},
		{w.half, half},
		{w.clock, clock},
		{w.am, am},
		{w.pm, pm},
		{w.allDay, allDay},
		{w.untilDay, untilDay},
		{w.workday, workday},
	} {
		put(simple.phrases, simple.role, nil)
	}
	put(strings.TrimSuffix(w.and, "|,"), and, nil)
	put(",", and, nil)
	for _, u := range [...]struct {
		phrases, often string
		unit           ical.Frequency
	}{
		{w.minutes, "", ical.Minutely},
		{w.hours, "", ical.Hourly},
		{w.days, w.daily, ical.Daily},
		{w.weeks, w.weekly, ical.Weekly},
		{w.monthsOf, w.monthly, ical.Monthly},
		{w.years, w.yearly, ical.Yearly},
	} {
		put(u.phrases, unit, func(s *sense) { s.unit = u.unit })
		put(u.often, often, func(s *sense) { s.often = u.unit })
	}
	put(w.noon, noon, func(s *sense) { s.noon = 12 })
	put(w.midnight, noon, func(s *sense) { s.noon = 0 })
	put(w.morning, part, func(s *sense) { s.part = 9 })
	put(w.midday, part, func(s *sense) { s.part = 14 })
	put(w.evening, part, func(s *sense) { s.part = 19 })
	put(w.thisEvening, part|partOfToday, func(s *sense) { s.part = 19 })
	return r
}

// token is a word of a text: what it was written as, and small and without
// accents, and where in the text it is.
type token struct {
	text, plain string
	quoted      bool
	from, to    int
}

func plain(s string) string { return foldtext.Plain(strings.ReplaceAll(s, "’", "'")) }

func tokens(text string) []token {
	var out []token
	add := func(from, to int) {
		word := text[from:to]
		out = append(out, token{text: word, plain: plain(word), from: from, to: to})
	}
	parts := strings.Split(text, `"`)
	begins := 0
	for i, part := range parts {
		from := begins
		begins += len(part) + 1
		if i%2 == 1 && i+1 < len(parts) {
			if word := strings.TrimSpace(part); word != "" {
				out = append(out, token{text: word, quoted: true, from: from - 1, to: from + len(part) + 1})
			}
			continue
		}
		for word := range strings.FieldsSeq(part) {
			from += strings.Index(text[from:], word)
			to := from + len(word)
			comma := strings.HasSuffix(word, ",") && len(word) > 1
			if comma {
				to--
			}
			if word[0] == '@' && to-from > 1 {
				add(from, from+1)
				from++
			}
			add(from, to)
			if comma {
				add(to, to+1)
				to++
			}
			from = to
		}
	}
	return out
}

// Read reads text, written at now, in now's zone. A time without a day is the
// next one it will be.
func (r Reader) Read(text string, now time.Time) Entry { return r.ReadOn(text, now, now) }

// ReadOn is Read of what was begun on a day, which a time without one is of.
func (r Reader) ReadOn(text string, now, begun time.Time) Entry {
	return r.parse(text, now, begun).entry()
}

func (r Reader) parse(text string, now, begun time.Time) *parser {
	p := &parser{Reader: r, now: now, begun: dateOf(begun, 0), text: tokens(text)}
	p.taken = make([]bool, len(p.text))
	for i := 0; i < len(p.text); {
		i += max(p.expression(i), 1)
	}
	return p
}

// take has the words from i to end be of what they mean.
func (p *parser) take(i, end int, m Meaning) {
	for j := i; j < end; j++ {
		p.taken[j] = true
	}
	p.said = append(p.said, Said{Meaning: m, From: p.text[i].from, To: p.text[end-1].to})
}

// literally reports whether the words from i to end are to be left as they are.
func (p *parser) literally(i, end int) bool {
	return len(p.literal) > 0 && slices.Contains(p.literal, plainly(p.text[i:end]))
}

// length is so many of a unit.
type length struct {
	n    int
	unit ical.Frequency
}

func (l length) after(t time.Time) time.Time {
	switch l.unit {
	case ical.Minutely:
		return t.Add(time.Duration(l.n) * time.Minute)
	case ical.Hourly:
		return t.Add(time.Duration(l.n) * time.Hour)
	case ical.Daily:
		return t.AddDate(0, 0, l.n)
	case ical.Weekly:
		return t.AddDate(0, 0, 7*l.n)
	case ical.Monthly:
		return t.AddDate(0, l.n, 0)
	default:
		return t.AddDate(l.n, 0, 0)
	}
}

// ofDay reports a length that is of days, not of hours.
func (l length) ofDay() bool { return l.unit != ical.Minutely && l.unit != ical.Hourly }

// hour is a time of day, in minutes, whether it says itself which half of the
// day it is in, and whether it is there.
type hour struct {
	minutes      int
	sure, stated bool
}

// parser is one reading of a text.
type parser struct {
	Reader
	now time.Time
	// begun is the day of what no day is said of.
	begun time.Time
	// hasName is that what is read has a name already, so that the text may be of
	// where it is alone.
	hasName bool
	text    []token
	taken   []bool

	day, lastDay time.Time
	// byWeekday is a day that was named by its weekday, which today may be.
	byWeekday  bool
	start, end hour
	part       int
	moment     time.Time
	duration   length
	rule       *ical.Rule
	until      time.Time
	wholeDay   bool
	priority   int64
	list       calendarapi.CalendarID
	categories []string
	said       []Said
}

// phrase is the longest phrase at i with one of roles, and how many words it
// is, 0 for none.
func (p *parser) phrase(i int, roles role) (sense, int) {
	for n := min(p.longest, len(p.text)-i); n > 0; n-- {
		var b strings.Builder
		for j := i; j < i+n; j++ {
			if p.text[j].quoted {
				return p.phraseOf(i, j-i, roles)
			}
			if j > i {
				b.WriteByte(' ')
			}
			b.WriteString(p.text[j].plain)
		}
		if s, ok := p.phrases[b.String()]; ok && s.roles&roles != 0 {
			return s, n
		}
	}
	return sense{}, 0
}

func (p *parser) phraseOf(i, n int, roles role) (sense, int) {
	short := *p
	short.text = p.text[:i+n]
	if n == 0 {
		return sense{}, 0
	}
	return short.phrase(i, roles)
}

func (p *parser) at(i int) string {
	if i < 0 || i >= len(p.text) || p.text[i].quoted {
		return ""
	}
	return p.text[i].plain
}

// expression takes what is said at i, and tells how many words it is, 0 for
// none.
func (p *parser) expression(i int) int {
	if p.text[i].quoted {
		return 0
	}
	before := *p
	for _, about := range [...]struct {
		meaning Meaning
		read    func(int) int
	}{
		{OfPriority, p.urgent},
		{OfList, p.listed},
		{OfCategory, p.category},
		{OfRepeat, p.repeats},
		{OfRepeat, p.ends},
		{OfWhen, p.wholeDays},
		{OfWhen, p.lasts},
		{OfWhen, p.later},
		{OfWhen, p.dates},
		{OfWhen, p.times},
		{OfWhen, p.partOfDay},
	} {
		n := about.read(i)
		if n == 0 {
			continue
		}
		if p.literally(i, i+n) {
			*p = before
		} else {
			p.take(i, i+n, about.meaning)
		}
		return n
	}
	return 0
}

func (p *parser) urgent(i int) int {
	s, n := p.phrase(i, urgency)
	if p.priority != 0 || n == 0 {
		return 0
	}
	p.priority = s.priority
	return n
}

func (p *parser) listed(i int) int {
	name, ok := strings.CutPrefix(p.text[i].text, "#")
	list, known := p.lists[letters(name)]
	if !ok || !known || p.list != "" {
		return 0
	}
	p.list = list
	return 1
}

func (p *parser) category(i int) int {
	name, ok := strings.CutPrefix(p.text[i].text, "#")
	if first, _ := utf8.DecodeRuneInString(name); !ok || !unicode.IsLetter(first) {
		return 0
	}
	p.categories = append(p.categories, name)
	return 1
}

// digits is a number of at most n digits, all of s.
func digits(s string, n int) (int, bool) {
	if s == "" || len(s) > n || strings.IndexFunc(s, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
		return 0, false
	}
	v, err := strconv.Atoi(s)
	return v, err == nil
}

// count is a number at i, in digits or words.
func (p *parser) count(i int) (int, int) {
	if v, ok := digits(p.at(i), 3); ok && v > 0 {
		return v, 1
	}
	s, n := p.phrase(i, number)
	return s.number, n
}

// length is a length of time at i: two hours, 90min, 1h30.
func (p *parser) length(i int) (length, int) {
	if v, n := p.count(i); n > 0 {
		if s, m := p.phrase(i+n, unit); m > 0 {
			return length{v, s.unit}, n + m
		}
		return length{}, 0
	}
	word := p.at(i)
	cut := strings.IndexFunc(word, func(r rune) bool { return r < '0' || r > '9' })
	if cut <= 0 {
		return length{}, 0
	}
	v, ok := digits(word[:cut], 3)
	if !ok || v == 0 {
		return length{}, 0
	}
	if s, ok := p.phrases[word[cut:]]; ok && s.roles&unit != 0 {
		return length{v, s.unit}, 1
	}
	if rest, ok := strings.CutPrefix(word[cut:], "h"); ok {
		if m, ok := digits(rest, 2); ok && len(rest) == 2 && m < 60 {
			return length{v*60 + m, ical.Minutely}, 1
		}
	}
	return length{}, 0
}

// lasts reads how long it is: for two hours.
func (p *parser) lasts(i int) int {
	_, n := p.phrase(i, lasting)
	if n == 0 || p.duration.n > 0 {
		return 0
	}
	l, m := p.length(i + n)
	if m == 0 {
		return 0
	}
	p.duration = l
	return n + m
}

// later reads how long it is until then: in two hours.
func (p *parser) later(i int) int {
	_, n := p.phrase(i, in)
	if n == 0 || !p.day.IsZero() || !p.moment.IsZero() {
		return 0
	}
	l, m := p.length(i + n)
	if m == 0 {
		return 0
	}
	if l.ofDay() {
		p.day = l.after(p.today())
	} else {
		p.moment = l.after(p.now).Truncate(time.Minute)
	}
	return n + m
}

func (p *parser) today() time.Time { return dateOf(p.now, 0) }

// dateOf is midnight of the day t is on, and days more.
func dateOf(t time.Time, days int) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d+days, 0, 0, 0, 0, t.Location())
}

func (p *parser) wholeDays(i int) int {
	_, n := p.phrase(i, allDay)
	p.wholeDay = p.wholeDay || n > 0
	return n
}

// repeats reads how it repeats: every two weeks, every monday and friday,
// daily.
func (p *parser) repeats(i int) int {
	if p.rule != nil {
		return 0
	}
	if s, n := p.phrase(i, often); n > 0 {
		r := ical.Repeat(s.often)
		p.rule = &r
		return n
	}
	_, n := p.phrase(i, every)
	if n == 0 {
		return 0
	}
	if _, m := p.phrase(i+n, workday); m > 0 {
		p.repeatOn(time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday)
		return n + m
	}
	if s, m := p.phrase(i+n, unit); m > 0 && s.unit > ical.Hourly {
		r := ical.Repeat(s.unit)
		p.rule = &r
		return n + m
	}
	if l, m := p.length(i + n); m > 0 && l.ofDay() {
		r := ical.Repeat(l.unit)
		r.Interval = l.n
		p.rule = &r
		return n + m
	}
	var days []time.Weekday
	for more := i + n; ; {
		s, m := p.phrase(more, weekday)
		if m == 0 {
			break
		}
		days = append(days, time.Weekday(s.weekday))
		n = more + m - i
		_, joined := p.phrase(n+i, and)
		if joined == 0 {
			break
		}
		more = n + i + joined
	}
	if len(days) == 0 {
		return 0
	}
	p.repeatOn(days...)
	return n
}

func (p *parser) repeatOn(days ...time.Weekday) {
	r := ical.Repeat(ical.Weekly)
	for _, d := range days {
		r.ByDay = append(r.ByDay, ical.WeekdayNum{Day: d})
	}
	p.rule = &r
}

// ends reads when it no longer repeats: until june 12.
func (p *parser) ends(i int) int {
	_, n := p.phrase(i, untilDay)
	if n == 0 || p.rule == nil || !p.until.IsZero() {
		return 0
	}
	day, m := p.date(i + n)
	if m == 0 {
		return 0
	}
	p.until = day
	return n + m
}

// dates reads the day, or the days, it is on.
func (p *parser) dates(i int) int {
	if !p.day.IsZero() {
		return 0
	}
	_, before := p.phrase(i, on|from)
	first, last, n := p.days(i + before)
	if n == 0 {
		before = 0
		if first, last, n = p.days(i); n == 0 {
			return 0
		}
	}
	p.day, p.lastDay = first, last
	return before + n
}

// days is a day at i, or a first and a last one.
func (p *parser) days(i int) (first, last time.Time, n int) {
	if first, last, n = p.span(i); n > 0 {
		return first, last, n
	}
	if first, n = p.date(i); n == 0 {
		return time.Time{}, time.Time{}, 0
	}
	if _, m := p.phrase(i+n, to); m > 0 {
		byWeekday := p.byWeekday
		if last, k := p.date(i + n + m); k > 0 {
			for last.Before(first) && p.byWeekday {
				last = last.AddDate(0, 0, 7)
			}
			if last.After(first) {
				p.byWeekday = byWeekday
				return first, last, n + m + k
			}
		}
		p.byWeekday = byWeekday
	}
	return first, time.Time{}, n
}

// span is days of one month: 12-14 june, june 12-14, 12 to 14 june.
func (p *parser) span(i int) (first, last time.Time, n int) {
	numbers := func(i int) (a, b, n int) {
		if one, two, ok := cutDash(p.at(i)); ok {
			a, okA := day(one)
			b, okB := day(two)
			if okA && okB {
				return a, b, 1
			}
			return 0, 0, 0
		}
		a, okA := day(p.at(i))
		_, m := p.phrase(i+1, to)
		b, okB := day(p.at(i + 1 + m))
		if okA && okB && m > 0 {
			return a, b, 2 + m
		}
		return 0, 0, 0
	}
	if a, b, n := numbers(i); n > 0 {
		_, m := p.phrase(i+n, of)
		s, k := p.phrase(i+n+m, month)
		if k > 0 {
			return p.inMonth(s.month, a, b, n+m+k)
		}
	}
	if s, k := p.phrase(i, month); k > 0 {
		if a, b, n := numbers(i + k); n > 0 {
			return p.inMonth(s.month, a, b, k+n)
		}
	}
	return time.Time{}, time.Time{}, 0
}

func (p *parser) inMonth(month, a, b, n int) (first, last time.Time, words int) {
	first, ok := p.coming(0, month, a)
	last, okLast := p.coming(first.Year(), month, b)
	if !ok || !okLast || !last.After(first) {
		return time.Time{}, time.Time{}, 0
	}
	return first, last, n
}

func cutDash(s string) (before, after string, ok bool) {
	if before, after, ok = strings.Cut(s, "-"); !ok {
		before, after, ok = strings.Cut(s, "–")
	}
	return before, after, ok
}

// day is the number of a day of a month: 12, 12th, 12., 1er.
func day(s string) (int, bool) {
	for _, end := range [...]string{"st", "nd", "rd", "th", ".", "er", "º", "o", "e"} {
		if cut, ok := strings.CutSuffix(s, end); ok {
			s = cut
			break
		}
	}
	d, ok := digits(s, 2)
	return d, ok && d >= 1 && d <= 31
}

// coming is a day of a month, that year or, for 0, the next time there is.
func (p *parser) coming(year, month, day int) (time.Time, bool) {
	years := []int{year}
	if year == 0 {
		now := p.now.Year()
		years = []int{now, now + 1, now + 2, now + 3, now + 4}
	}
	for _, y := range years {
		d := time.Date(y, time.Month(month), day, 0, 0, 0, 0, p.now.Location())
		if d.Day() == day && int(d.Month()) == month && (year != 0 || !d.Before(p.today())) {
			return d, true
		}
	}
	return time.Time{}, false
}

// year is a year at i.
func (p *parser) year(i int) (int, int) {
	skipped := 0
	if _, m := p.phrase(i, of); m > 0 {
		skipped = m
	}
	if y, ok := digits(p.at(i+skipped), 4); ok && y >= 1900 && y < 2200 {
		return y, skipped + 1
	}
	return 0, 0
}

// date is a day at i: tomorrow, next friday, june 12, 12/6.
func (p *parser) date(i int) (time.Time, int) {
	if s, n := p.phrase(i, today); n > 0 && s.roles&partOfToday == 0 {
		return dateOf(p.now, s.days), n
	}
	if d, n := p.numeric(i); n > 0 {
		return d, n
	}
	if d, n := p.named(i); n > 0 {
		return d, n
	}
	return p.weekdayAt(i)
}

// named is a day with the name of its month.
func (p *parser) named(i int) (time.Time, int) {
	// A weekday may stand before it: friday, june 12.
	before := 0
	if s, n := p.phrase(i, weekday); n > 0 && s.roles&month == 0 {
		before = n
		_, comma := p.phrase(i+n, and)
		before += comma
		_, article := p.phrase(i+before, on)
		before += article
	}
	i += before
	number, words := 0, 0
	named, n := p.phrase(i, month)
	if n > 0 {
		if d, ok := day(p.at(i + n)); ok {
			number, words = d, n+1
		}
	}
	if d, ok := day(p.at(i)); ok && words == 0 {
		_, m := p.phrase(i+1, of)
		if named, n = p.phrase(i+1+m, month); n > 0 {
			number, words = d, 1+m+n
		}
	}
	if words == 0 {
		return time.Time{}, 0
	}
	comma := 0
	if p.at(i+words) == "," {
		comma = 1
	}
	y, m := p.year(i + words + comma)
	if m > 0 {
		words += comma + m
	}
	d, ok := p.coming(y, named.month, number)
	if !ok {
		return time.Time{}, 0
	}
	return d, before + words
}

// numeric is a day in numbers: 2026-06-12, 12/6, 12.6.2026.
func (p *parser) numeric(i int) (time.Time, int) {
	word := p.at(i)
	for _, mark := range [...]string{"-", "/", "."} {
		parts := strings.Split(word, mark)
		if mark == "." && len(parts) == 3 && parts[2] == "" {
			parts = parts[:2]
		} else if mark == "." && len(parts) == 2 {
			continue
		}
		if len(parts) != 3 && (len(parts) != 2 || mark == "-") {
			continue
		}
		var v [3]int
		all := true
		for j, part := range parts {
			n, ok := digits(part, 4)
			v[j], all = n, all && ok
		}
		if !all {
			continue
		}
		year, month, day := v[2], v[0], v[1]
		switch {
		case len(parts) == 3 && len(parts[0]) == 4:
			year, month, day = v[0], v[1], v[2]
		case mark == "-":
			continue
		case p.words.dayFirst:
			month, day = day, month
		}
		if len(parts) == 3 && year < 100 {
			year += 2000
		}
		if d, ok := p.coming(year, month, day); ok {
			return d, 1
		}
	}
	return time.Time{}, 0
}

// weekdayAt is the next day of a weekday, or, of next, that of next week.
func (p *parser) weekdayAt(i int) (time.Time, int) {
	_, before := p.phrase(i, next)
	s, n := p.phrase(i+before, weekday)
	if n == 0 {
		if s, n = p.phrase(i+before, unit); n > 0 && s.unit > ical.Hourly {
			_, after := p.phrase(i+n, next)
			if before+after > 0 {
				return length{1, s.unit}.after(p.today()), before + n + after
			}
		}
		return time.Time{}, 0
	}
	_, after := p.phrase(i+before+n, next)
	if s.roles&short != 0 && !strings.HasSuffix(p.at(i+before), ".") && before+after == 0 && !p.introduced(i, n) {
		return time.Time{}, 0
	}
	ahead := (s.weekday - int(p.now.Weekday()) + 7) % 7
	if before+after > 0 {
		toMonday := (8 - int(p.now.Weekday())) % 7
		if toMonday == 0 {
			toMonday = 7
		}
		return dateOf(p.now, toMonday+(s.weekday+6)%7), before + n + after
	}
	p.byWeekday = true
	return dateOf(p.now, ahead), n
}

// introduced reports a short word that is a day by what is about it: a number
// follows, or it is last or on it, and no article makes a thing of it, as in
// the sun.
func (p *parser) introduced(i, n int) bool {
	if strings.IndexFunc(p.at(i+n), unicode.IsDigit) == 0 {
		return true
	}
	_, said := p.phrase(max(i-1, 0), on)
	return i+n >= len(p.text) && (i == 0 || said != 1) || p.at(i-1) == "on"
}

// times reads a time, or from when to when.
func (p *parser) times(i int) int {
	if p.start.stated {
		return 0
	}
	_, begins := p.phrase(i, from)
	if begins > 0 {
		if a, b, n := p.between(i + begins); n > 0 {
			p.start, p.end = a, b
			return begins + n
		}
	}
	_, before := p.phrase(i, at)
	a, b, n := p.between(i + before)
	if n == 0 {
		if a, n = p.hour(i+before, before > 0); n == 0 {
			if before == 0 {
				return 0
			}
			before = 0
			if a, b, n = p.between(i); n == 0 {
				if a, n = p.hour(i, false); n == 0 {
					return 0
				}
			}
		}
	}
	p.start, p.end = a, b
	return before + n
}

// between is a time and another: 10-12, 10:00 to 11:30.
func (p *parser) between(i int) (from, until hour, n int) {
	if one, two, ok := cutDash(p.at(i)); ok && one != "" && two != "" {
		whole := *p
		whole.text = []token{{plain: one}}
		from, okA := whole.hour(0, true)
		whole.text = append([]token{{plain: two}}, p.text[i+1:]...)
		until, okB := whole.hour(0, true)
		if okA > 0 && okB > 0 {
			return halves(from, until), until, okB
		}
	}
	from, n = p.hour(i, true)
	_, m := p.phrase(i+n, to)
	if n == 0 || m == 0 {
		return hour{}, hour{}, 0
	}
	until, k := p.hour(i+n+m, true)
	if k == 0 {
		return hour{}, hour{}, 0
	}
	return halves(from, until), until, n + m + k
}

// halves is from in the half of the day that until says: 2-4pm.
func halves(from, until hour) hour {
	if !from.sure && until.sure && until.minutes >= 12*60 && from.minutes+12*60 < until.minutes && from.minutes < 12*60 {
		from.minutes += 12 * 60
		from.sure = true
	}
	return from
}

// hour is a time of day at i. A number alone is one only where it is said to
// be.
func (p *parser) hour(i int, said bool) (hour, int) {
	if s, n := p.phrase(i, noon); n > 0 {
		return hour{s.noon * 60, true, true}, n
	}
	if _, n := p.phrase(i, half); n > 0 {
		if v, m := p.count(i + n); m > 0 && v <= 12 {
			minutes := v*60 + 30
			if p.words.halfBefore {
				minutes -= 60
			}
			return p.half(hour{minutes, false, true}, i, n+m)
		}
	}
	word := p.at(i)
	h, minutes, marked, padded := 0, 0, false, false
	rest := word
	if cut := strings.IndexFunc(word, func(r rune) bool { return r < '0' || r > '9' }); cut >= 0 {
		rest = word[:cut]
		tail := word[cut:]
		word = tail
		minutesOf := func(s string) bool {
			m, ok := digits(s, 2)
			if !ok || len(s) != 2 || m > 59 {
				return false
			}
			minutes, marked = m, true
			return true
		}
		number := func(s string) (string, string) {
			if at := strings.IndexFunc(s, func(r rune) bool { return r < '0' || r > '9' }); at >= 0 {
				return s[:at], s[at:]
			}
			return s, ""
		}
		switch {
		case strings.HasPrefix(tail, ":"), strings.HasPrefix(tail, "h") && len(tail) > 1, strings.HasPrefix(tail, "u") && len(tail) > 1,
			strings.HasPrefix(tail, ".") && (said || p.words.dots) && len(tail) > 1:
			m, after := number(tail[1:])
			if !minutesOf(m) {
				return hour{}, 0
			}
			word = after
		}
	} else {
		word = ""
	}
	v, ok := digits(rest, 2)
	if !ok || v > 24 {
		return hour{}, 0
	}
	h, padded = v, len(rest) == 2 && rest[0] == '0'
	out := hour{h*60 + minutes, padded || h > 12 || h == 0, true}
	if word != "" {
		s, ok := p.phrases[word]
		switch {
		case !ok:
			return hour{}, 0
		case s.roles&(am|pm) != 0:
			return inHalf(out, s.roles&pm != 0), 1
		case s.roles&clock == 0:
			return hour{}, 0
		}
		marked = true
		out.sure = out.sure || !p.words.afternoon
	}
	n := 1
	if _, m := p.phrase(i+n, clock); m > 0 {
		n, marked = n+m, true
		out.sure = out.sure || !p.words.afternoon
		if m, ok := digits(p.at(i+n), 2); ok && minutes == 0 && len(p.at(i+n)) == 2 && m < 60 {
			out.minutes += m
			n++
		}
	}
	if s, m := p.phrase(i+n, am|pm); m > 0 {
		return inHalf(out, s.roles&pm != 0), n + m
	}
	if !marked && !said {
		return hour{}, 0
	}
	return p.half(out, i, n)
}

// half is a time with the half of the day that is said after it.
func (p *parser) half(h hour, i, n int) (hour, int) {
	if s, m := p.phrase(i+n, am|pm); m > 0 {
		return inHalf(h, s.roles&pm != 0), n + m
	}
	return h, n
}

func inHalf(h hour, afternoon bool) hour {
	switch {
	case afternoon && h.minutes < 12*60:
		h.minutes += 12 * 60
	case !afternoon && h.minutes >= 12*60 && h.minutes < 13*60:
		h.minutes -= 12 * 60
	}
	h.sure = true
	return h
}

// partOfDay reads a part of the day: morning, tonight.
func (p *parser) partOfDay(i int) int {
	s, n := p.phrase(i, part)
	if n == 0 || p.part > 0 {
		return 0
	}
	switch {
	case s.roles&partOfToday != 0 && p.day.IsZero():
		p.day = p.today()
	case p.day.IsZero() && !p.start.stated:
		return 0
	}
	p.part = s.part
	return n
}

// located takes out where it is: what follows a word for it that stands after
// what was said of when, or before a name, to the end or the next of those.
func (p *parser) located() string {
	for i := range p.text {
		if p.taken[i] || p.text[i].quoted {
			continue
		}
		_, n := p.phrase(i, place)
		if n != 1 || i+1 >= len(p.text) || p.taken[i+1] {
			continue
		}
		first, _ := utf8.DecodeRuneInString(p.text[i+1].text)
		if p.at(i) != "@" && !unicode.IsUpper(first) && !p.text[i+1].quoted && (i == 0 && !p.hasName || i > 0 && !p.taken[i-1]) {
			continue
		}
		end := i + 1
		for end < len(p.text) && !p.taken[end] {
			end++
		}
		if i == 0 && end == len(p.text) && !p.hasName || p.literally(i, end) {
			continue
		}
		where := p.join(i+1, end)
		p.take(i, end, OfPlace)
		return where
	}
	return ""
}

// join is the words from i to end that were not taken, as they were written.
func (p *parser) join(i, end int) string {
	var b strings.Builder
	for ; i < end; i++ {
		if p.taken[i] {
			continue
		}
		if b.Len() > 0 && p.text[i].text != "," {
			b.WriteByte(' ')
		}
		b.WriteString(p.text[i].text)
	}
	return strings.Trim(b.String(), " ,")
}

// entry is what was read, brought together.
func (p *parser) entry() Entry {
	out := Entry{Priority: p.priority, List: p.list, Categories: p.categories}
	out.Location = p.located()
	out.Summary = p.join(0, len(p.text))
	slices.SortFunc(p.said, func(a, b Said) int { return a.From - b.From })
	out.Said = p.said
	p.settle()
	start := p.day
	switch {
	case !p.moment.IsZero():
		start = p.moment
		out.Start = calendarapi.At(start)
	case p.start.stated && !p.wholeDay:
		start = p.onDay(p.day, p.start)
		out.Start = calendarapi.At(start)
	case !p.day.IsZero():
		out.Start = calendarapi.DayOf(p.day)
	}
	switch {
	case out.Start.IsZero():
	case p.duration.n > 0:
		if out.Start.Kind == calendarapi.Day && p.duration.ofDay() {
			out.End = calendarapi.DayOf(p.duration.after(start))
		} else if out.Start.Kind != calendarapi.Day {
			out.End = calendarapi.At(p.duration.after(start))
		}
	case p.end.stated && out.Start.Kind != calendarapi.Day:
		day := p.day
		if !p.lastDay.IsZero() {
			day = p.lastDay
		}
		end := p.onDay(day, p.end)
		if !end.After(start) {
			end = end.AddDate(0, 0, 1)
		}
		out.End = calendarapi.At(end)
	case !p.lastDay.IsZero() && out.Start.Kind == calendarapi.Day:
		out.End = calendarapi.DayOf(dateOf(p.lastDay, 1))
	}
	if p.rule != nil {
		if !p.until.IsZero() {
			p.rule.Until = ical.DayOf(p.until)
			if out.Start.Kind != calendarapi.Day {
				p.rule.Until = ical.At(dateOf(p.until, 1).Add(-time.Second).UTC())
			}
		}
		out.Rule = p.rule.String()
	}
	return out
}

// settle finds the day and the half of it that were left to be understood.
func (p *parser) settle() {
	if p.part > 0 && !p.start.stated {
		p.start = hour{p.part * 60, true, true}
	}
	if p.start.stated && !p.start.sure {
		early := p.start.minutes < 7*60 && p.words.afternoon
		if (p.part >= 14 || p.part == 0 && early) && p.start.minutes < 12*60 {
			p.start.minutes += 12 * 60
			if p.end.stated && !p.end.sure && p.end.minutes < 12*60 {
				p.end.minutes += 12 * 60
			}
		}
	}
	passed := p.start.stated && !p.onDay(p.today(), p.start).After(p.now)
	from := p.begun
	if from.Equal(p.today()) && passed {
		from = dateOf(from, 1)
	}
	switch {
	case p.day.IsZero() && (p.start.stated || p.rule != nil) && p.moment.IsZero():
		p.day = p.firstFrom(from)
	case p.byWeekday && p.day.Equal(p.today()) && (passed || !p.start.stated):
		p.day = dateOf(p.day, 7)
		if !p.lastDay.IsZero() {
			p.lastDay = dateOf(p.lastDay, 7)
		}
	}
}

// firstFrom is the first day from a day on that it repeats on, the day itself
// where no weekdays were said.
func (p *parser) firstFrom(day time.Time) time.Time {
	if p.rule == nil || len(p.rule.ByDay) == 0 {
		return day
	}
	for !slices.ContainsFunc(p.rule.ByDay, func(d ical.WeekdayNum) bool { return d.Day == day.Weekday() }) {
		day = dateOf(day, 1)
	}
	return day
}

func (p *parser) onDay(day time.Time, h hour) time.Time {
	y, m, d := day.Date()
	return time.Date(y, m, d, 0, h.minutes, 0, 0, p.now.Location())
}
