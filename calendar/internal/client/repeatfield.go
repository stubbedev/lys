package client

import (
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// frequencies are those that can be chosen, with what one of each is called.
var frequencies = [...]struct {
	every ical.Frequency
	unit  string
}{
	{ical.Daily, "calendar-unit-days"}, {ical.Weekly, "calendar-unit-weeks"}, {ical.Monthly, "calendar-unit-months"}, {ical.Yearly, "calendar-unit-years"},
}

// The ways for something that repeats to end, as they are listed.
const (
	endsNever = iota
	endsOn
	endsAfter
)

const (
	mostInterval = 99
	mostTimes    = 999
	// usualTimes and usualMonths are how long something repeats that was just
	// told to end.
	usualTimes  = 10
	usualMonths = 3
	// lastOf is the last of a weekday in a month, as a rule counts them.
	lastOf = -1
)

// repeatField is how something repeats: one of the usual ways, or one put
// together below them.
type repeatField struct {
	f *form
	// start is the day it is on first.
	start func() widget.Date
	taken func(rule string)
	rule  ical.Rule

	root   *widget.Box
	usual  *widget.Dropdown
	rules  []string
	custom *widget.Box
	every  *widget.SpinButton
	unit   *widget.Dropdown
	days   *widget.Box
	day    [weekLong]*widget.ToggleButton
	month  *widget.Dropdown
	months []ical.Rule
	ends   *widget.Dropdown
	until  *widget.Button
	on     *widget.Label
	times  *widget.SpinButton
}

func newRepeatField(f *form, start func() widget.Date, taken func(rule string)) *repeatField {
	cfg, t := f.c.cfg, locale.T()
	r := &repeatField{f: f, start: start, taken: taken, rule: ical.Repeat(ical.Weekly)}
	r.usual = f.choice("calendar-event-repeat", r.choose)
	r.unit = f.choice("calendar-repeat-unit", func(i int) {
		r.change(func() { r.rule = ical.Repeat(frequencies[i].every); r.rule.Interval = int(r.every.Value()) })
	})
	r.month = f.choice("calendar-repeat-month-day", func(i int) {
		r.change(func() { r.rule.ByDay, r.rule.ByMonthDay = r.months[i].ByDay, r.months[i].ByMonthDay })
	})
	r.ends = f.choice("calendar-repeat-ends", r.end)
	spin := func(message string, most float64, take func(n int)) *widget.SpinButton {
		s := widget.NewSpinButton(cfg.Face(styling.Body), 0, 1, most, 1, 0)
		s.SetAccessibleName(t.Get(message))
		s.OnValueChanged = func(v float64) { r.change(func() { take(int(v)) }) }
		return s
	}
	r.every = spin("calendar-repeat-every", mostInterval, func(n int) { r.rule.Interval = n })
	r.times = spin("calendar-repeat-count", mostTimes, func(n int) { r.rule.Count = n })
	r.on = widget.NewLabel(cfg.Face(styling.Body), "", 0)
	r.until = widget.NewButton(r.on, 0, 0)
	r.until.AddClass(css.Ghost, css.Small, "calendar-field", "calendar-day-field")
	r.until.SetTooltip(t.Get("calendar-repeat-last-day"))
	r.until.OnClick = func() {
		f.c.pickDay(r.until, widget.DateOf(r.rule.Until.In(f.c.cfg.Zone)), func(d widget.Date) { r.change(func() { r.rule.Until = ical.DayOf(midnight(d, time.UTC)) }) })
	}
	r.days = widget.NewBox(widget.Row, cfg.Space(tokens.Space2XS), 0)
	r.days.AddClass("calendar-weekdays")
	r.days.SetAccessibleName(t.Get("calendar-repeat-weekdays"))
	for i := range r.day {
		day := (f.c.names.FirstWeekday() + time.Weekday(i)) % weekLong
		b := widget.NewToggleButton(widget.NewLabel(cfg.Face(styling.Caption), f.c.names.WeekdayName(day), 0), 0, 0)
		b.AddClass(css.Small, "calendar-weekday")
		b.SetAccessibleName(f.c.names.LongWeekdayName(day))
		b.OnToggled = func(on bool) { r.onDay(day, on) }
		r.day[i] = b
		r.days.Append(b, false)
	}
	line := func(of ...widget.Widget) *widget.Box {
		b := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
		for _, w := range of {
			b.AppendAligned(w, false, widget.AlignCenter)
		}
		return b
	}
	word := widget.NewLabel(cfg.Face(styling.Body), t.Get("calendar-repeat-every"), 0)
	word.AddClass("calendar-repeat-word")
	r.custom = widget.NewBox(widget.Column, cfg.Space(tokens.SpaceXS), 0)
	r.custom.AddClass("calendar-repeat-custom")
	r.custom.SetAccessibleName(t.Get("calendar-repeat-choose"))
	for _, l := range []*widget.Box{line(word, r.every, r.unit), r.days, line(r.month), line(r.ends, r.until, r.times)} {
		r.custom.Append(l, false)
	}
	r.root = widget.NewBox(widget.Column, 0, 0)
	r.root.Append(r.usual, false)
	r.root.Append(r.custom, false)
	return r
}

func (r *repeatField) row() { r.f.row(symbolic.Repeat, "calendar-event-repeat", r.root) }

// show has the field say rule.
func (r *repeatField) show(rule string) {
	defer r.f.fills()()
	var chosen int
	r.rules, chosen = r.f.c.rules(rule)
	r.usual.SetItems(append(mapped(r.rules, r.f.c.sayRule), locale.T().Get("calendar-repeat-choose")), chosen)
	r.custom.SetVisible(false)
	if parsed, err := ical.ParseRule(rule, r.f.c.cfg.Zone); err == nil {
		r.rule = parsed
	}
}

// choose takes one of the usual ways, or, for the last, opens what one is put
// together with, beginning from what it was.
func (r *repeatField) choose(i int) {
	if i < len(r.rules) {
		r.custom.SetVisible(false)
		r.taken(r.rules[i])
		return
	}
	if _, ok := repeatMessages[r.rule.Every]; !ok {
		r.rule = ical.Repeat(ical.Weekly)
	}
	r.custom.SetVisible(true)
	r.change(func() {})
}

// change has the rule be as by leaves it, and the fields after it.
func (r *repeatField) change(by func()) {
	by()
	r.fill()
	r.taken(r.rule.String())
}

func (r *repeatField) onDay(day time.Weekday, on bool) {
	if r.f.filling {
		return
	}
	r.change(func() {
		days := slices.DeleteFunc(r.weekdays(), func(d time.Weekday) bool { return d == day })
		if on || len(days) == 0 {
			days = append(days, day)
		}
		slices.SortFunc(days, func(a, b time.Weekday) int { return int((a+6)%weekLong) - int((b+6)%weekLong) })
		r.rule.ByDay = mapped(days, func(d time.Weekday) ical.WeekdayNum { return ical.WeekdayNum{Day: d} })
	})
}

// weekdays are those a week it repeats in has it on.
func (r *repeatField) weekdays() []time.Weekday {
	if len(r.rule.ByDay) == 0 {
		return []time.Weekday{r.start().Weekday()}
	}
	return mapped(r.rule.ByDay, func(d ical.WeekdayNum) time.Weekday { return d.Day })
}

func (r *repeatField) end(i int) {
	r.change(func() {
		r.rule.Count, r.rule.Until = 0, ical.Moment{}
		switch i {
		case endsOn:
			r.rule.Until = ical.DayOf(midnight(r.start().AddMonths(usualMonths), time.UTC))
		case endsAfter:
			r.rule.Count = usualTimes
		}
	})
}

// monthly are the ways to be on the day d of a month: by its number, by the
// how manieth of its weekday it is, and by being the last of those.
func monthly(d widget.Date) []ical.Rule {
	number, weekday := ical.Repeat(ical.Monthly), ical.Repeat(ical.Monthly)
	number.ByMonthDay = []int{d.Day}
	nth := (d.Day-1)/weekLong + 1
	weekday.ByDay = []ical.WeekdayNum{{Nth: nth, Day: d.Weekday()}}
	last := ical.Repeat(ical.Monthly)
	last.ByDay = []ical.WeekdayNum{{Nth: lastOf, Day: d.Weekday()}}
	switch {
	case d.AddDays(weekLong).Month == d.Month:
		return []ical.Rule{number, weekday}
	case nth > 4:
		return []ical.Rule{number, last}
	default:
		return []ical.Rule{number, weekday, last}
	}
}

func sameDays(a, b ical.Rule) bool {
	return slices.Equal(a.ByDay, b.ByDay) && slices.Equal(a.ByMonthDay, b.ByMonthDay)
}

func (r *repeatField) fill() {
	defer r.f.fills()()
	c, t := r.f.c, locale.T()
	r.every.SetValue(float64(r.rule.Interval))
	units, chosen := make([]string, len(frequencies)), 0
	for i, f := range frequencies {
		units[i] = t.Get(f.unit, i18n.Int("count", int64(r.rule.Interval)))
		if f.every == r.rule.Every {
			chosen = i
		}
	}
	r.unit.SetItems(units, chosen)
	r.days.SetVisible(r.rule.Every == ical.Weekly)
	if r.rule.Every == ical.Weekly {
		on := r.weekdays()
		for i, b := range r.day {
			b.SetActive(slices.Contains(on, (c.names.FirstWeekday()+time.Weekday(i))%weekLong))
		}
	}
	r.month.SetVisible(r.rule.Every == ical.Monthly)
	if r.rule.Every == ical.Monthly {
		r.months = monthly(r.start())
		bare := len(r.rule.ByDay)+len(r.rule.ByMonthDay) == 0
		at := slices.IndexFunc(r.months, func(m ical.Rule) bool { return bare || sameDays(m, r.rule) })
		if at < 0 {
			at, r.months = len(r.months), append(r.months, r.rule)
		}
		r.month.SetItems(mapped(r.months, func(m ical.Rule) string {
			if said, ok := c.sayDays(m); ok {
				return said
			}
			return t.Get("calendar-repeat-custom")
		}), at)
	}
	ends := endsNever
	switch {
	case r.rule.Count > 0:
		ends = endsAfter
		r.times.SetValue(float64(r.rule.Count))
	case !r.rule.Until.IsZero():
		ends = endsOn
		r.on.SetText(c.shortDate(widget.DateOf(r.rule.Until.In(c.cfg.Zone))))
	}
	r.ends.SetItems([]string{t.Get("calendar-repeat-never"), t.Get("calendar-repeat-end-on"), t.Get("calendar-repeat-end-after", i18n.Int("count", int64(r.rule.Count)))}, ends)
	r.until.SetVisible(ends == endsOn)
	r.times.SetVisible(ends == endsAfter)
}

// dayOf is the day a moment is on, today for none.
func (c *Client) dayOf(m calendarapi.Moment) widget.Date {
	if m.IsZero() {
		return c.today()
	}
	return widget.DateOf(m.In(c.cfg.Zone))
}
