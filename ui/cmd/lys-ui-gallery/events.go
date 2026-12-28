package main

import (
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/ui"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// eventViewHeight is how high the gallery shows the views of events.
const eventViewHeight = 480

// diary is the events of the time grid, month grid and agenda sections.
type diary struct {
	events []widget.Event
	made   int
}

// newDiary is a diary of the days around today.
func newDiary(today widget.Date) *diary {
	at := func(day, hour, minute, minutes int) widget.EventTimes {
		d := today.AddDays(day)
		start := time.Date(d.Year, d.Month, d.Day, hour, minute, 0, 0, time.Local)
		return widget.EventTimes{Start: start, End: start.Add(time.Duration(minutes) * time.Minute)}
	}
	days := func(from, to int) widget.EventDays {
		return widget.EventDays{First: today.AddDays(from), Last: today.AddDays(to)}
	}
	work, home, travel, course := render.RGB(0x3b, 0x82, 0xf6), render.RGB(0x10, 0xb9, 0x81), render.RGB(0xf5, 0x9e, 0x0b), render.RGB(0x8b, 0x5c, 0xf6)
	return &diary{events: []widget.Event{
		{ID: "sprint", When: days(-2, 1), Title: "Sprint 41", Color: work},
		{ID: "visit", When: days(0, 2), Title: "Visitors from Aarhus", Color: course, State: widget.EventTentative},
		{ID: "tax", When: days(0, 0), Title: "File the VAT return", Color: travel, Todo: widget.TodoOpen},
		{ID: "stand-up", When: at(0, 9, 0, 15), Title: "Stand-up", Color: work},
		{ID: "review", When: at(0, 10, 0, 90), Title: "Design review", Detail: "Room 3", Color: work},
		{ID: "bank", When: at(0, 10, 30, 30), Title: "Call the bank", Color: home},
		{ID: "lunch", When: at(1, 12, 0, 60), Title: "Lunch with Ada", Color: home, State: widget.EventDeclined},
		{ID: "course", When: at(1, 13, 0, 150), Title: "Accessibility course", Detail: "Online", Color: course},
		{ID: "hold", When: at(2, 9, 0, 180), Color: work, State: widget.EventBusy},
		{ID: "train", When: at(3, 14, 10, 165), Title: "Train to Skagen", Detail: "Coach 21, seat 46", Color: travel},
	}}
}

// Events implements widget.EventModel.
func (d *diary) Events(_, _ widget.Date) []widget.Event { return d.events }

func (d *diary) source() widget.EventSource {
	return widget.EventSource{Model: d, Zone: time.Local, Now: time.Now}
}

func (d *diary) change(id widget.EventID, change func(e *widget.Event)) {
	if i := slices.IndexFunc(d.events, func(e widget.Event) bool { return e.ID == id }); i >= 0 {
		change(&d.events[i])
	}
}

func (d *diary) add(e widget.Event) {
	d.made++
	e.ID = widget.EventID(fmt.Sprint("made-", d.made))
	d.events = append(d.events, e)
}

// intents apply what the user asks to the diary; refresh shows it.
func (d *diary) intents(refresh func()) widget.EventIntents {
	return widget.EventIntents{
		OnDelete: func(id widget.EventID) {
			d.events = slices.DeleteFunc(d.events, func(e widget.Event) bool { return e.ID == id })
			refresh()
		},
		OnToggle: func(id widget.EventID) {
			d.change(id, func(e *widget.Event) {
				if e.Todo == widget.TodoDone {
					e.Todo = widget.TodoOpen
				} else {
					e.Todo = widget.TodoDone
				}
			})
			refresh()
		},
	}
}

func (d *diary) edits(refresh func()) widget.EventEdits {
	place := func(id widget.EventID, when widget.EventWhen) {
		d.change(id, func(e *widget.Event) { e.When = when })
		refresh()
	}
	return widget.EventEdits{
		OnCreate: func(when widget.EventWhen) {
			d.add(widget.Event{When: when, Title: "New event", Color: render.RGB(0x3b, 0x82, 0xf6)})
			refresh()
		},
		OnMove:   place,
		OnResize: place,
		OnCopy: func(id widget.EventID, when widget.EventWhen) {
			if i := slices.IndexFunc(d.events, func(e widget.Event) bool { return e.ID == id }); i >= 0 {
				copied := d.events[i]
				copied.When = when
				d.add(copied)
				refresh()
			}
		},
	}
}

func timeGrid(today widget.Date) ui.Node {
	d := newDiary(today)
	return ui.TimeGrid(d.source(), today, 4).SizeRequest(0, eventViewHeight).Classes(css.Card).
		With(func(g *widget.TimeGrid) { g.EventIntents, g.EventEdits = d.intents(g.Refresh), d.edits(g.Refresh) })
}

func monthGrid(today widget.Date) ui.Node {
	d := newDiary(today)
	return ui.MonthGrid(d.source(), today).SizeRequest(0, eventViewHeight).Classes(css.Card).
		With(func(g *widget.MonthGrid) { g.EventIntents, g.EventEdits = d.intents(g.Refresh), d.edits(g.Refresh) })
}

func agenda(today widget.Date) ui.Node {
	d := newDiary(today)
	return ui.AgendaList(d.source(), today.AddDays(-2), 14).SizeRequest(0, eventViewHeight).Classes(css.Card).
		With(func(a *widget.AgendaList) { a.EventIntents = d.intents(a.Refresh) })
}
