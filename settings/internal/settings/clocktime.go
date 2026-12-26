package settings

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/daytime"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	hoursPerDay      = 24
	minutesPerHr     = 60
	everyMinute      = 1
	everyFiveMinutes = 5
)

func clockHourFormat(cycle strftime.HourCycle) string {
	if cycle == strftime.Hour12 {
		return "%-I %p"
	}
	return "%H"
}

// clockCycle is the hour cycle the bar's clock shows, 24-hour while its
// format does not compile.
func clockCycle(k *kit) strftime.HourCycle {
	l, err := clockLayout(k.store)
	if err != nil {
		log.Printf("settings: the hours as the clock shows them, showing 24-hour: %v", err)
		return strftime.Hour24
	}
	return l.HourCycle()
}

func hourLabels(k *kit) []string {
	labels := make([]string, hoursPerDay)
	format := clockHourFormat(clockCycle(k))
	names := k.host.timeLocale()
	for h := range hoursPerDay {
		at := time.Date(2000, time.January, 1, h, 0, 0, 0, time.UTC)
		text, err := names.Format(format, at)
		if err != nil {
			log.Printf("settings: hour %d as the clock shows it, showing it as digits: %v", h, err)
			text = fmt.Sprintf("%02d", h)
		}
		labels[h] = text
	}
	return labels
}

// clockTimeLabel is at as the bar's clock shows a time of day, in the
// session's locale: "10:00 PM" on a 12-hour clock, "22:00" on a 24-hour
// one, as the hour pickers read it.
func clockTimeLabel(k *kit, at daytime.Time) string {
	text, err := k.host.timeLocale().Format(clockTimeFormat(clockCycle(k)), at.On(time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)))
	if err != nil {
		log.Printf("settings: %s as the clock shows it, showing it as HH:MM: %v", at, err)
		return at.String()
	}
	return text
}

func minuteChoices(step, current int) []int {
	out := make([]int, 0, minutesPerHr/step+1)
	for m := 0; m < minutesPerHr; m += step {
		out = append(out, m)
	}
	if !slices.Contains(out, current) {
		out = append(out, current)
		slices.Sort(out)
	}
	return out
}

type clockTimeEditor struct {
	onBox
	slot       slot[daytime.Time]
	avoid      func() (daytime.Time, bool)
	step       int
	hourLabels []string
	hour       *widget.Dropdown
	minute     *widget.Dropdown
	hours      []int
	minutes    []int
	problem    *inlineState
}

func newClockTimeEditor(k *kit, s slot[daytime.Time], name string, step int, avoid func() (daytime.Time, bool)) *clockTimeEditor {
	t := locale.T()
	e := &clockTimeEditor{slot: s, avoid: avoid, step: step, hourLabels: hourLabels(k)}
	e.root = rootBox{gapBox(widget.Column), owned{e}}
	e.hour = widget.NewDropdown(widget.TextFace{Font: k.face, Px: k.textPx()}, nil, -1)
	e.hour.SetAccessibleName(t.Get("settings-clock-time-hour", i18n.Str("name", name)))
	e.minute = widget.NewDropdown(widget.TextFace{Font: k.face, Px: k.textPx()}, nil, -1)
	e.minute.SetAccessibleName(t.Get("settings-clock-time-minute", i18n.Str("name", name)))
	e.hour.OnSelect = func(int) { e.write() }
	e.minute.OnSelect = func(int) { e.write() }
	e.problem = k.inlineState()
	row := gapBox(widget.Row)
	row.AppendAligned(e.hour, false, widget.AlignCenter)
	row.AppendAligned(k.label(":", css.DimLabel), false, widget.AlignCenter)
	row.AppendAligned(e.minute, false, widget.AlignCenter)
	e.root.Append(row, false)
	e.root.Append(e.problem.widget(), false)
	e.refresh()
	return e
}

func anyClockTime() (daytime.Time, bool) { return daytime.Time{}, false }

// clockTimeSlot is the time of day at at, as HH:MM.
func clockTimeSlot(at valuePlace) slot[daytime.Time] {
	return mapped(slotOf[string](at), daytime.Parse, func(t daytime.Time) (string, error) { return t.String(), nil })
}

// clockTimeOf is the time s holds, false while it holds none.
func clockTimeOf(s slot[daytime.Time]) func() (daytime.Time, bool) {
	return func() (daytime.Time, bool) {
		at, set, err := s.lookup()
		return at, set && err == nil
	}
}

func (e *clockTimeEditor) value() (daytime.Time, error) {
	at, set, err := e.slot.lookup()
	if err == nil && !set {
		err = errors.New("no time of day is set")
	}
	return at, err
}

func (e *clockTimeEditor) write() {
	h, mi := e.hour.Selected(), e.minute.Selected()
	if _, err := e.value(); err != nil || h < 0 || h >= len(e.hours) || mi < 0 || mi >= len(e.minutes) {
		return
	}
	at, err := daytime.At(e.hours[h], e.minutes[mi])
	if err == nil {
		err = e.slot.set(at)
	}
	e.refresh()
	if err != nil {
		e.problem.Error(locale.T().Get("settings-clock-time-not-set"), err, nil)
	}
}

func (e *clockTimeEditor) refresh() {
	at, err := e.value()
	if err != nil {
		e.problem.Error(locale.T().Get("settings-clock-time-unreadable"), err, nil)
		e.hour.SetEnabled(false)
		e.minute.SetEnabled(false)
		return
	}
	e.problem.Clear()
	e.hour.SetEnabled(true)
	e.minute.SetEnabled(true)
	avoided, avoiding := e.avoid()
	clashes := func(h, m int) bool { return avoiding && h == avoided.Hour() && m == avoided.Minute() }
	e.hours = e.hours[:0]
	labels := make([]string, 0, hoursPerDay)
	for h := range hoursPerDay {
		if h == at.Hour() || !clashes(h, at.Minute()) {
			e.hours = append(e.hours, h)
			labels = append(labels, e.hourLabels[h])
		}
	}
	e.minutes = slices.DeleteFunc(minuteChoices(e.step, at.Minute()), func(m int) bool { return m != at.Minute() && clashes(at.Hour(), m) })
	setChoices(e.hour, labels, slices.Index(e.hours, at.Hour()))
	setChoices(e.minute, minuteLabels(e.minutes), slices.Index(e.minutes, at.Minute()))
}

func minuteLabels(minutes []int) []string {
	labels := make([]string, len(minutes))
	for i, m := range minutes {
		labels[i] = fmt.Sprintf("%02d", m)
	}
	return labels
}
