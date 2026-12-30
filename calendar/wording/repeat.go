package wording

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/ui/widget"
)

var repeatMessages = map[ical.Frequency]string{
	ical.Daily: "calendar-repeat-days", ical.Weekly: "calendar-repeat-weeks", ical.Monthly: "calendar-repeat-months", ical.Yearly: "calendar-repeat-years",
}

func workdays() ical.Rule {
	r := ical.Repeat(ical.Weekly)
	for day := time.Monday; day <= time.Friday; day++ {
		r.ByDay = append(r.ByDay, ical.WeekdayNum{Day: day})
	}
	return r
}

func everyOther(f ical.Frequency) ical.Rule {
	r := ical.Repeat(f)
	r.Interval = 2
	return r
}

// usualRules are the ways to repeat that are offered, "" for not at all.
var usualRules = []string{
	"", ical.Repeat(ical.Daily).String(), workdays().String(), ical.Repeat(ical.Weekly).String(),
	everyOther(ical.Weekly).String(), ical.Repeat(ical.Monthly).String(), ical.Repeat(ical.Yearly).String(),
}

// Rules are the ways to choose from for something that repeats by rule.
func (w Words) Rules(rule string) (choices []string, chosen int) {
	parsed, err := ical.ParseRule(rule, w.Zone)
	if err == nil {
		rule = parsed.String()
	}
	if at := slices.Index(usualRules, rule); at >= 0 {
		return usualRules, at
	}
	return append(slices.Clone(usualRules), rule), len(usualRules)
}

// LastOf is the last of a weekday in a month, as a rule counts them.
const LastOf = -1

// Worded reports whether there are words for what repeats every f.
func Worded(f ical.Frequency) bool {
	_, ok := repeatMessages[f]
	return ok
}

// nthNames are what the messages call the weeks of a month.
var nthNames = map[int]string{1: "first", 2: "second", 3: "third", 4: "fourth", 5: "fifth", LastOf: "last"}

// nthMessages are for the days whose names some languages count as another
// gender.
var nthMessages = map[time.Weekday]string{time.Saturday: "calendar-repeat-nth-saturday", time.Sunday: "calendar-repeat-nth-sunday"}

// DayOfMonth is the one day of a month that r is on, false for another rule.
func (w Words) DayOfMonth(r ical.Rule) (string, bool) {
	t := locale.T()
	switch {
	case r.Every != ical.Monthly:
	case len(r.ByMonthDay) == 1 && len(r.ByDay) == 0 && r.ByMonthDay[0] > 0:
		return i18n.Unisolated(t.Get("calendar-repeat-day-number", i18n.Str("day", strconv.Itoa(r.ByMonthDay[0])))), true
	case len(r.ByDay) == 1 && len(r.ByMonthDay) == 0:
		on := r.ByDay[0]
		if nth, ok := nthNames[on.Nth]; ok {
			return i18n.Unisolated(t.Get(cmp.Or(nthMessages[on.Day], "calendar-repeat-nth-weekday"), i18n.Str("nth", nth), i18n.Str("weekday", w.Names.Weekdays[on.Day]))), true
		}
	}
	return "", false
}

// Rule is how something repeats, in words: what it leaves out of a rule
// that is too much for them is that it is made by hand.
func (w Words) Rule(rule string) string {
	t := locale.T()
	if rule == "" {
		return t.Get("calendar-repeat-none")
	}
	r, err := ical.ParseRule(rule, w.Zone)
	message, ok := repeatMessages[r.Every]
	if err != nil || !ok {
		return t.Get("calendar-repeat-custom")
	}
	bare := r
	bare.Count, bare.Until = 0, ical.Moment{}
	text := t.Get(message, i18n.Int("count", int64(r.Interval)))
	if bare.Equal(workdays()) {
		text = t.Get("calendar-repeat-workdays")
	} else {
		bare.ByDay, bare.ByMonthDay = nil, nil
		plain := ical.Repeat(r.Every)
		plain.Interval, plain.WeekStart = r.Interval, r.WeekStart
		ofMonth, once := w.DayOfMonth(r)
		if !bare.Equal(plain) || !once && (len(r.ByMonthDay) > 0 || slices.ContainsFunc(r.ByDay, func(d ical.WeekdayNum) bool { return d.Nth != 0 })) {
			return t.Get("calendar-repeat-custom")
		}
		if once {
			text += " " + ofMonth
		} else if len(r.ByDay) > 0 {
			days := make([]string, len(r.ByDay))
			for i, d := range r.ByDay {
				days[i] = w.Names.ShortWeekdays[d.Day]
			}
			text = t.Get("calendar-repeat-on", i18n.Str("every", text), i18n.Str("days", strings.Join(days, ", ")))
		}
	}
	switch {
	case r.Count > 0:
		text = t.Get("calendar-repeat-times", i18n.Str("every", text), i18n.Int("count", int64(r.Count)))
	case !r.Until.IsZero():
		text = t.Get("calendar-repeat-until", i18n.Str("every", text), i18n.Str("date", w.Date(widget.DateOf(r.Until.In(w.Zone)))))
	}
	return i18n.Unisolated(text)
}
