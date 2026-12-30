package settings

import (
	"slices"
	"strconv"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/daytime"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

var weekdays = []config.Weekday{
	config.WeekdayMon, config.WeekdayTue, config.WeekdayWed, config.WeekdayThu,
	config.WeekdayFri, config.WeekdaySat, config.WeekdaySun,
}

const (
	scheduleFrom = "22:00"
	scheduleTo   = "07:00"
)

// dndScheduleList is the do-not-disturb schedule, each window titled by
// its times as the clock shows them.
var dndScheduleList = cardRowFor(func(k *kit) cardSpec {
	return cardSpec{
		title: func(item map[string]any, _ int) string { return scheduleTitle(k, item) },
		fields: []cardField{
			{key: "days", label: "settings-schedule-days", editor: func(k *kit, s valuePlace) control { return newWeekdaysEditor(k, slotOf[[]string](s)) }},
			scheduleTimeField(rangeFrom),
			scheduleTimeField(rangeTo),
		},
		blank: func() map[string]any { return map[string]any{"from": scheduleFrom, "to": scheduleTo} },
		keep:  func(m map[string]any) bool { return keyed("from")(m) && keyed("to")(m) },
		clean: func(m map[string]any) map[string]any {
			if emptyStored(m["days"]) {
				delete(m, "days")
			}
			return m
		},
	}
})

// rangeEnd is one end of a range of clock times: its key, the other
// end's, which it may not equal, and its label.
type rangeEnd struct{ key, other, label string }

var (
	rangeFrom = rangeEnd{key: "from", other: "to", label: "settings-schedule-from"}
	rangeTo   = rangeEnd{key: "to", other: "from", label: "settings-schedule-to"}
)

func scheduleTimeField(end rangeEnd) cardField {
	return cardField{label: end.label, keys: []string{end.key}, item: func(k *kit, field func(key string) valuePlace) control {
		return clockTimeApart(k, field, end)
	}}
}

func clockTimeApart(k *kit, field func(key string) valuePlace, end rangeEnd) *clockTimeEditor {
	return newClockTimeEditor(k, clockTimeSlot(field(end.key)), locale.T().Get(end.label), everyFiveMinutes, clockTimeOf(clockTimeSlot(field(end.other))))
}

func clockRangeRow(r *rowSpec) {
	r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control { return newClockRange(k, s) }
}

// clockRange is a range of clock times, its ends on two lines where one is too
// narrow for both.
type clockRange struct {
	onFlow
	from, to *clockTimeEditor
}

func newClockRange(k *kit, s valuePlace) *clockRange {
	field := func(key string) valuePlace { return nestedPlace(s, []string{key}) }
	c := &clockRange{
		from: clockTimeApart(k, field, rangeFrom),
		to:   clockTimeApart(k, field, rangeTo),
	}
	gap := widget.Current().Spacing
	c.root = rootFlow{widget.NewWrapBox(gap, gap, widget.JustifyEnd), owned{c}}
	c.root.AddClass("clock-range")
	t := locale.T()
	for _, part := range []struct {
		label  string
		editor *clockTimeEditor
	}{{"settings-schedule-from", c.from}, {"settings-schedule-to", c.to}} {
		end := gapBox(widget.Row)
		end.AppendAligned(k.label(t.Get(part.label), css.DimLabel), false, widget.AlignCenter)
		end.AppendAligned(part.editor.widget(), false, widget.AlignCenter)
		c.root.Append(end)
	}
	return c
}

// fit has the range under its row's text, which it would leave no room beside.
func (c *clockRange) fit() widget.ItemControlFit { return widget.ItemControlWide }

func (c *clockRange) refresh() {
	c.from.refresh()
	c.to.refresh()
}

// scheduleTitle is the window's times, or that one is no time of day,
// which the card's time editor shows with the error behind it.
func scheduleTitle(k *kit, item map[string]any) string {
	from, fromErr := daytime.Parse(valueText(item["from"]))
	to, toErr := daytime.Parse(valueText(item["to"]))
	if fromErr != nil || toErr != nil {
		return locale.T().Get("settings-clock-time-unreadable")
	}
	return locale.T().Get("settings-schedule-range", i18n.Str("from", clockTimeLabel(k, from)), i18n.Str("to", clockTimeLabel(k, to)), i18n.Str("overnight", strconv.FormatBool(!to.After(from))))
}

type weekdaysEditor struct {
	onChips
	slot slot[[]string]
}

func newWeekdaysEditor(k *kit, s slot[[]string]) *weekdaysEditor {
	t := locale.T()
	labels := make([]string, len(weekdays))
	for i, d := range weekdays {
		labels[i] = t.Get("settings-weekday-" + string(d))
	}
	e := &weekdaysEditor{slot: s}
	e.root = rootChips{newChipGroup(k, widget.ChooseMany, labels), owned{e}}
	e.root.AddClass("weekdays-editor")
	e.root.OnChanged = func(int, bool) { e.slot.commit(e, e.selected()) }
	e.refresh()
	return e
}

func (e *weekdaysEditor) selected() []string {
	out := []string{}
	for _, i := range e.root.Checked() {
		out = append(out, string(weekdays[i]))
	}
	return out
}

func (e *weekdaysEditor) refresh() {
	stored := e.slot.shown()
	markChips(e.root.ChoiceChips, func(i int) bool { return slices.Contains(stored, string(weekdays[i])) })
}
