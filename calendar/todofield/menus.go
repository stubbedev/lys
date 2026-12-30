package todofield

import (
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/ui/widget"
)

// Option is an entry of a menu that has one of several, nil for no icon.
func Option(icon *widget.Icon, label string, chosen bool, do func()) widget.MenuItem {
	return widget.MenuItem{Icon: icon, Label: label, Kind: widget.ItemRadio, Checked: chosen, OnClick: do}
}

// DaysMenu has the days a todo is put off to most, and every other in a month at
// at where there is one. No day is the zero one.
func (c Config) DaysMenu(t calendarapi.Todo, at widget.Boundser, to func(widget.Date)) []widget.MenuItem {
	words, today := locale.T(), c.Words.Today()
	var on widget.Date
	if planned := t.Planned(); !planned.IsZero() {
		on = widget.DateOf(planned.In(c.Words.Zone))
	}
	day := func(icon, message string, day widget.Date) widget.MenuItem {
		return Option(c.Icon(icon), words.Get(message), day == on, func() { to(day) })
	}
	out := []widget.MenuItem{
		day(symbolic.Sun, "calendar-today", today), day(symbolic.Sunrise, "calendar-tomorrow", today.AddDays(1)),
		day(symbolic.ArrowRight, "calendar-next-week", c.Words.WeekEnd().AddDays(1)),
	}
	if c.ChooseDay != nil {
		from := on
		if from.IsZero() {
			from = today
		}
		out = append(out, widget.MenuItem{Icon: c.Icon(symbolic.Calendar), Label: words.Get("calendar-todo-choose-day"), OnClick: func() { c.ChooseDay(at, from, to) }})
	}
	return append(out, widget.MenuSeparator(), Option(c.Icon(symbolic.Close), words.Get("calendar-todo-no-day"), on.IsZero(), func() { to(widget.Date{}) }))
}

func (c Config) LevelsMenu(is Level, to func(Level)) []widget.MenuItem {
	var out []widget.MenuItem
	for _, l := range Levels {
		out = append(out, Option(l.Icon(c.Metrics), l.Said(), l == is, func() { to(l) }))
	}
	return out
}

// ListsMenu has the lists that a todo can be in.
func (c Config) ListsMenu(is calendarapi.CalendarID, to func(calendarapi.CalendarID)) []widget.MenuItem {
	var out []widget.MenuItem
	for _, k := range c.Lists() {
		icon := c.Icon(symbolic.List)
		icon.SetTint(c.Color(k))
		out = append(out, Option(icon, k.Look.Name, k.ID == is, func() { to(k.ID) }))
	}
	return out
}

// RulesMenu has the usual ways to repeat.
func (c Config) RulesMenu(is string, to func(rule string)) []widget.MenuItem {
	rules, chosen := c.Words.Rules(is)
	out := make([]widget.MenuItem, len(rules))
	for i, rule := range rules {
		out[i] = Option(nil, c.Words.Rule(rule), i == chosen, func() { to(rule) })
	}
	return out
}
