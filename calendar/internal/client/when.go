package client

import (
	"cmp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// usualLength is how long an event lasts that nobody said the end of.
	usualLength = time.Hour
	noon        = 12
	dayHours    = 24
	hourMinutes = 60
)

// readTime is the time of day that text says, as in 9, 930, 9:30, 21h30 or
// 9.30 pm; morning and afternoon are how the user's language marks the halves
// of the day.
func readTime(text, morning, afternoon string) (widget.TimeOfDay, bool) {
	text = strings.ToLower(strings.TrimSpace(text))
	at := strings.IndexFunc(text, func(r rune) bool { return !unicode.IsDigit(r) && !strings.ContainsRune(":.h ", r) })
	half := ""
	if at >= 0 {
		text, half = text[:at], strings.ReplaceAll(text[at:], ".", "")
	}
	parts := strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsDigit(r) })
	if len(parts) == 1 && len(parts[0]) > 2 {
		cut := len(parts[0]) - 2
		parts = []string{parts[0][:cut], parts[0][cut:]}
	}
	if len(parts) == 0 || len(parts) > 2 || len(parts) == 2 && len(parts[1]) != 2 {
		return widget.TimeOfDay{}, false
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil {
		return widget.TimeOfDay{}, false
	}
	minute := 0
	if len(parts) == 2 {
		if minute, err = strconv.Atoi(parts[1]); err != nil {
			return widget.TimeOfDay{}, false
		}
	}
	marks := func(names ...string) bool {
		for _, name := range names {
			if name != "" && half == strings.ToLower(name) {
				return true
			}
		}
		return false
	}
	switch {
	case half == "":
	case hour < 1 || hour > noon:
		return widget.TimeOfDay{}, false
	case marks(afternoon, "pm", "p"):
		hour = hour%noon + noon
	case marks(morning, "am", "a"):
		hour %= noon
	default:
		return widget.TimeOfDay{}, false
	}
	return widget.TimeOfDay{Hour: hour, Minute: minute}, hour < dayHours && minute < hourMinutes
}

func timeOn(d widget.Date, t widget.TimeOfDay, zone *time.Location) time.Time {
	return time.Date(d.Year, d.Month, d.Day, t.Hour, t.Minute, 0, 0, zone)
}

func timeOf(t time.Time) widget.TimeOfDay {
	return widget.TimeOfDay{Hour: t.Hour(), Minute: t.Minute()}
}

func dayMoment(d widget.Date) calendarapi.Moment { return calendarapi.DayOf(midnight(d, time.UTC)) }

// momentLike is t kept as like is: what floats goes on floating, and an
// instant stays in its zone.
func momentLike(t time.Time, like calendarapi.Moment) calendarapi.Moment {
	if like.Kind == calendarapi.Floating {
		_, offset := t.Zone()
		return calendarapi.Moment{Kind: calendarapi.Floating, Seconds: t.Unix() + int64(offset)}
	}
	return calendarapi.Moment{Kind: calendarapi.Instant, Seconds: t.Unix(), Zone: like.Zone}
}

// moments are the start and the end of when, kept as start and end were.
func moments(when widget.EventWhen, start, end calendarapi.Moment) (from, to calendarapi.Moment) {
	switch w := when.(type) {
	case widget.EventDays:
		return dayMoment(w.First), dayMoment(w.Last.AddDays(1))
	case widget.EventTimes:
		return momentLike(w.Start, start), momentLike(w.End, end)
	default:
		panic("calendar: an event at no time")
	}
}

// whenField is when an event is, changed in place.
type whenField struct {
	c              *Client
	root           *widget.Box
	from, until    *widget.Button
	fromDay, toDay *widget.Label
	starts, ends   *widget.Entry
	dash           *widget.Label
	allDay         *widget.Switch
	when           widget.EventWhen
	// timed is what it goes back to once it is no longer of whole days.
	timed   widget.EventTimes
	extent  extent
	changed func()
	// showing is set while the field shows a time rather than takes one.
	showing bool
}

func newWhenField(c *Client, x extent, changed func()) *whenField {
	cfg, t := c.cfg, locale.T()
	f := &whenField{c: c, extent: x, changed: changed}
	day := func(message string, pick func(widget.Date)) (*widget.Button, *widget.Label) {
		text := widget.NewLabel(cfg.Face(styling.Body), "", 0)
		b := widget.NewButton(text, 0, 0)
		b.AddClass(css.Ghost, css.Small, "calendar-field", "calendar-day-field")
		b.SetTooltip(t.Get(message))
		b.OnClick = func() { f.chooseDay(b, pick) }
		return b, text
	}
	clock := func(message string, take func(widget.TimeOfDay)) *widget.Entry {
		return c.clockEntry(message, func(at widget.TimeOfDay, said bool) {
			if !f.showing && said {
				take(at)
				f.changed()
			}
		})
	}
	f.from, f.fromDay = day("calendar-starts-on", f.startOn)
	f.until, f.toDay = day("calendar-ends-on", f.endOn)
	f.starts = clock("calendar-starts-at", f.startAt)
	f.ends = clock("calendar-ends-at", f.endAt)
	f.starts.AddClass("starts")
	f.ends.AddClass("ends")
	f.dash = widget.NewLabel(cfg.Face(styling.Body), "–", 0)
	f.dash.AddClass(css.DimLabel)
	f.allDay = widget.NewSwitch(false)
	f.allDay.SetAccessibleName(t.Get("calendar-all-day"))
	f.allDay.OnChanged = f.setAllDay

	line := widget.NewWrapBox(0, 0, widget.JustifyStart)
	for _, w := range []widget.Widget{f.from, f.starts, f.dash, f.ends, f.until} {
		line.Append(w)
	}
	whole := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	whole.AddClass("calendar-field-line")
	whole.AppendAligned(f.allDay, false, widget.AlignCenter)
	whole.AppendAligned(widget.NewLabel(cfg.Face(styling.Body), t.Get("calendar-all-day"), 0), false, widget.AlignCenter)
	f.root = widget.NewBox(widget.Column, cfg.Space(tokens.SpaceXS), 0)
	f.root.Append(line, false)
	f.root.Append(whole, false)
	return f
}

func (f *whenField) chooseDay(at *widget.Button, pick func(widget.Date)) {
	first, last := daysOf(f.when)
	day := first
	if at == f.until {
		day = last
	}
	f.c.pickDay(at, day, func(d widget.Date) {
		pick(d)
		f.show(f.when)
		f.changed()
	})
}

// pickDay opens a month below at to pick a day of.
func (c *Client) pickDay(at *widget.Button, day widget.Date, pick func(widget.Date)) {
	var dismiss func()
	cal := c.newCalendar(day, func(d widget.Date) {
		if dismiss != nil {
			dismiss()
			pick(d)
		}
	})
	dismiss = widget.OpenPopover(at, at, c.card("calendar-date-popover", cal), widget.PopoverOptions{Focus: cal, Gap: widget.PopoverGap()})
}

// clockEntry is a time of day in an entry, which is marked while it does not
// read; take hears the time as it is typed, or that there is none.
func (c *Client) clockEntry(message string, take func(at widget.TimeOfDay, said bool)) *widget.Entry {
	e := widget.NewEntry(c.cfg.Face(styling.Body), 0)
	e.AddClass("calendar-field", "calendar-time-field", css.Numeric)
	sample := c.names.FormatTime(noon-2, hourMinutes-1)
	e.SetWidthText(sample)
	e.SetAccessibleName(locale.T().Get(message))
	e.OnChanged = func(text string) {
		e.SetWidthText(cmp.Or(text, sample))
		at, ok := readTime(text, c.names.clock.AM, c.names.clock.PM)
		e.SetClass("error", !ok && text != "")
		if ok || text == "" {
			take(at, ok)
		}
	}
	return e
}

// startOn moves it whole to begin on d.
func (f *whenField) startOn(d widget.Date) {
	first, _ := daysOf(f.when)
	days := int(d.Time().Sub(first.Time()) / (dayHours * time.Hour))
	switch w := f.when.(type) {
	case widget.EventDays:
		f.when = widget.EventDays{First: d, Last: w.Last.AddDays(days)}
	case widget.EventTimes:
		f.when = widget.EventTimes{Start: w.Start.AddDate(0, 0, days), End: w.End.AddDate(0, 0, days)}
	}
}

// endOn has it end on d, or moves it whole where that is before it begins.
func (f *whenField) endOn(d widget.Date) {
	first, _ := daysOf(f.when)
	if d.Before(first) {
		f.startOn(d)
		return
	}
	switch w := f.when.(type) {
	case widget.EventDays:
		f.when = widget.EventDays{First: w.First, Last: d}
	case widget.EventTimes:
		end := timeOn(d, timeOf(w.End), f.c.cfg.Zone)
		if !end.After(w.Start) {
			end = end.AddDate(0, 0, 1)
		}
		f.when = widget.EventTimes{Start: w.Start, End: end}
	}
}

// startAt moves it to begin at t, as long as it was.
func (f *whenField) startAt(t widget.TimeOfDay) {
	w, ok := f.when.(widget.EventTimes)
	if !ok {
		return
	}
	start := timeOn(widget.DateOf(w.Start), t, f.c.cfg.Zone)
	end := start.Add(w.End.Sub(w.Start))
	f.when = widget.EventTimes{Start: start, End: end}
	f.showing = true
	f.ends.SetText(f.c.names.clockTime(end))
	f.showing = false
}

// endAt has it end at the next t after it begins.
func (f *whenField) endAt(t widget.TimeOfDay) {
	w, ok := f.when.(widget.EventTimes)
	if !ok {
		return
	}
	end := timeOn(widget.DateOf(w.Start), t, f.c.cfg.Zone)
	if !end.After(w.Start) {
		end = end.AddDate(0, 0, 1)
	}
	f.when = widget.EventTimes{Start: w.Start, End: end}
}

func (f *whenField) setAllDay(on bool) {
	if f.showing {
		return
	}
	first, last := daysOf(f.when)
	if on {
		if w, ok := f.when.(widget.EventTimes); ok {
			f.timed = w
		}
		f.when = widget.EventDays{First: first, Last: last}
	} else {
		start := timeOn(first, timeOf(f.timed.Start), f.c.cfg.Zone)
		f.when = widget.EventTimes{Start: start, End: start.Add(f.timed.End.Sub(f.timed.Start))}
	}
	f.show(f.when)
	f.changed()
}

// show has the field say when.
func (f *whenField) show(when widget.EventWhen) {
	f.showing = true
	defer func() { f.showing = false }()
	f.when = when
	first, last := daysOf(when)
	times, timed := when.(widget.EventTimes)
	f.fromDay.SetText(f.c.shortDate(first))
	f.toDay.SetText(f.c.shortDate(last))
	f.allDay.SetOn(!timed)
	for _, w := range []*widget.Entry{f.starts, f.ends} {
		w.SetVisible(timed)
		w.RemoveClass("error")
	}
	f.until.SetVisible(!timed || first != last || f.extent == whole)
	if timed {
		f.timed = times
		f.starts.SetText(f.c.names.clockTime(times.Start))
		f.ends.SetText(f.c.names.clockTime(times.End))
	} else if f.timed.Start.IsZero() {
		start := f.c.nextHour(first)
		f.timed = widget.EventTimes{Start: start, End: start.Add(usualLength)}
	}
}

func (f *whenField) setEnabled(on bool) {
	for _, w := range []interface{ SetEnabled(bool) }{f.from, f.until, f.allDay} {
		w.SetEnabled(on)
	}
	f.starts.SetReadOnly(!on)
	f.ends.SetReadOnly(!on)
}

// nextHour is the hour after now on day d.
func (c *Client) nextHour(d widget.Date) time.Time {
	now := c.cfg.Now().In(c.cfg.Zone)
	return timeOn(d, widget.TimeOfDay{Hour: min(now.Hour()+1, dayHours-1)}, c.cfg.Zone)
}

// shortDate is a day in few words, with its year where that is not this one.
func (c *Client) shortDate(d widget.Date) string {
	message := "calendar-short-date"
	if d.Year != c.today().Year {
		message = "calendar-short-date-year"
	}
	return i18n.Unisolated(locale.T().Get(message,
		i18n.Str("weekday", c.names.WeekdayName(d.Weekday())), i18n.Str("day", strconv.Itoa(d.Day)),
		i18n.Str("month", c.names.ShortMonthName(d.Month)), i18n.Str("year", strconv.Itoa(d.Year))))
}

// sayWhen is when in one line.
func (c *Client) sayWhen(when widget.EventWhen) string {
	first, last := daysOf(when)
	from, to := c.shortDate(first), c.shortDate(last)
	if w, ok := when.(widget.EventTimes); ok {
		from += ", " + c.names.clockTime(w.Start)
		end := c.names.clockTime(w.End)
		if first == last {
			return from + " – " + end
		}
		return from + " – " + to + ", " + end
	}
	if first == last {
		return from
	}
	return from + " – " + to
}

// card is the content of a popover, around w.
func (c *Client) card(class string, w widget.Widget) *widget.Box {
	card := widget.NewBox(widget.Column, 0, c.cfg.Space(tokens.SpaceSM))
	card.AddClass(class)
	card.Append(w, false)
	return card
}

// popover opens one of the window.
func (c *Client) popover(cfg app.PopoverConfig) (dismiss func()) {
	cfg.Gap = widget.PopoverGap()
	dismiss, err := c.cfg.Host.Popover(cfg)
	if err != nil {
		c.cfg.Log.Printf("calendar: %v", err)
		return func() {}
	}
	return dismiss
}
