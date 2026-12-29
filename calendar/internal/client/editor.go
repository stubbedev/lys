package client

import (
	"net/url"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// extent is how much of an event an editor has.
type extent uint8

const (
	// brief is what most events have, for a popover, and whole all there is,
	// for the sheet.
	brief extent = iota
	whole
)

// draft is an event being written: as it was, with an Entry of 0 for one there
// is none of yet, and as it is to be.
type draft struct {
	was      calendarapi.Details
	calendar calendarapi.CalendarID
	event    calendarapi.Event
}

func newDraft(d calendarapi.Details) draft {
	e := d.Event
	e.Guests, e.Alarms, e.Categories = slices.Clone(e.Guests), slices.Clone(e.Alarms), slices.Clone(e.Categories)
	return draft{was: d, calendar: d.Calendar, event: e}
}

func (d draft) fresh() bool { return d.was.Key.Entry == 0 }

func (d draft) changed() bool {
	return d.calendar != d.was.Calendar || !reflect.DeepEqual(d.event, d.was.Event)
}

// editor has the fields of an event, each changed in place. Enter saves and
// Escape leaves.
type editor struct {
	form
	draft
	extent extent

	when     *whenField
	place    *widget.Entry
	repeat   *widget.Dropdown
	rules    []string
	reminder *widget.Dropdown
	alarms   []calendarapi.Alarm

	// slot is the time a new event was begun at, which it has until its words
	// or the user say another.
	slot widget.EventWhen
	// chosen is whether the user set a time by hand.
	chosen bool
}

func (c *Client) dot(color render.Color) widget.Widget {
	d := widget.NewColorSwatch(color)
	d.AddClass("calendar-dot")
	return d
}

func newEditor(c *Client, d draft, x extent, leave func()) *editor {
	e := &editor{form: newForm(c, "calendar-event", leave), draft: d, extent: x}
	e.save = func() {
		e.leave()
		e.keep()
	}
	e.slot = c.book.when(d.event.Start, d.event.End)

	e.name("calendar-new-event", d.event.Summary, e.titled)
	e.when = newWhenField(c, x, func() {
		e.chosen = true
		e.setWhen(e.when.when)
	})
	e.row(symbolic.Clock, "calendar-event-when", e.when.root)
	e.when.show(e.slot)
	e.place = e.text("calendar-event-where", d.event.Location, func(s string) { e.event.Location = s })
	e.row(symbolic.Globe, "calendar-event-where", e.place)
	e.addCall()
	e.repeat = e.choice("calendar-event-repeat", func(i int) { e.event.Rule = e.rules[i] })
	e.row(symbolic.Repeat, "calendar-event-repeat", e.repeat)
	e.reminder = e.choice("calendar-event-reminder", func(i int) { e.event.Alarms = reminded(e.event.Alarms, e.alarms, i) })
	e.row(symbolic.Bell, "calendar-event-reminder", e.reminder)
	calendars := e.calendars(func(k calendarapi.Calendar) bool { return k.Holds.Events }, e.calendar, func(id calendarapi.CalendarID) { e.calendar = id })
	calendars.SetEnabled(!d.was.ReadOnly)
	e.row(symbolic.Calendar, "calendar-event-calendar", calendars)
	e.addGuests()
	tall := briefNoteH
	if x == whole {
		tall = wholeNoteH
	}
	e.addNote(d.event.Description, tall, func(s string) { e.event.Description = s })
	if x == whole {
		e.addRest()
	}
	e.fill()
	if d.was.ReadOnly {
		e.lock()
	}
	return e
}

// fill has the fields that depend on others show what the event has.
func (e *editor) fill() {
	e.filling = true
	defer func() { e.filling = false }()
	var chosen int
	e.rules, chosen = e.c.rules(e.event.Rule)
	e.repeat.SetItems(mapped(e.rules, e.c.sayRule), chosen)
	e.alarms = e.c.offerAlarms(e.reminder, e.event.Alarms, e.wholeDays())
}

func (e *editor) wholeDays() bool { return e.event.Start.Kind == calendarapi.Day }

func (e *editor) setWhen(when widget.EventWhen) {
	days := e.wholeDays()
	e.event.Start, e.event.End = moments(when, e.event.Start, e.event.End)
	if days != e.wholeDays() {
		e.event.Alarms = nil
		e.fill()
	}
	if e.fresh() {
		e.c.views.shown.draft(when)
	}
}

// titled takes the title, and of a new event the time, the place and the
// repetition that its words say.
func (e *editor) titled(text string) {
	e.event.Summary = strings.TrimSpace(text)
	if !e.fresh() {
		return
	}
	read := e.c.cfg.Reader.Read(text, e.c.cfg.Now().In(e.c.cfg.Zone))
	when := e.slot
	if !read.Start.IsZero() {
		said := read.Event(e.c.cfg.Now().In(e.c.cfg.Zone), usualLength)
		when = e.c.book.when(said.Start, said.End)
	}
	if !e.chosen && !reflect.DeepEqual(when, e.when.when) {
		e.when.show(when)
		e.setWhen(when)
	}
	if read.Start.IsZero() && read.Location == "" && read.Rule == "" {
		e.read()
		return
	}
	e.event.Summary, e.event.Location, e.event.Rule, e.event.Categories = read.Summary, read.Location, read.Rule, read.Categories
	e.filling = true
	e.place.SetText(read.Location)
	e.filling = false
	e.fill()
	parts := []string{title(read.Summary), e.c.sayWhen(e.when.when)}
	if read.Location != "" {
		parts = append(parts, read.Location)
	}
	if read.Rule != "" {
		parts = append(parts, e.c.sayRule(read.Rule))
	}
	e.read(parts...)
}

// addCall has a button to join the meeting an event links to.
func (e *editor) addCall() {
	call := e.was.Call
	if call.URL == "" {
		return
	}
	name := call.Service
	if u, err := url.Parse(call.URL); name == "" && err == nil {
		name = u.Host
	}
	b := widget.NewButton(widget.NewLabel(e.c.cfg.Face(styling.Body), locale.T().Get("calendar-join"), 0), 0, 0)
	b.AddClass(css.SuggestedAction, css.Small)
	b.OnClick = func() { e.c.cfg.Host.OpenURI(call.URL) }
	service := widget.NewLabel(e.c.cfg.Face(styling.Body), name, 0)
	service.SetEllipsize(widget.EllipsizeEnd)
	line := widget.NewBox(widget.Row, e.c.cfg.Space(tokens.SpaceSM), 0)
	line.AddClass("calendar-field-line")
	line.AppendAligned(service, true, widget.AlignCenter)
	line.AppendAligned(b, false, widget.AlignCenter)
	e.row(symbolic.Video, "calendar-event-call", line)
}

var answerMessages = map[ical.Answer]string{
	ical.Accepted: "calendar-answer-accepted", ical.Declined: "calendar-answer-declined", ical.Tentative: "calendar-answer-tentative",
}

func personName(p calendarapi.Person) string {
	if p.Name != "" {
		return p.Name
	}
	return p.Address
}

// addGuests lists who comes.
func (e *editor) addGuests() {
	if len(e.event.Guests) == 0 {
		return
	}
	t := locale.T()
	list := widget.NewBox(widget.Column, e.c.cfg.Space(tokens.Space2XS), 0)
	person := func(name, note string) {
		who := widget.NewLabel(e.c.cfg.Face(styling.Body), name, 0)
		who.SetEllipsize(widget.EllipsizeEnd)
		what := widget.NewLabel(e.c.cfg.Face(styling.Caption), note, 0)
		what.AddClass(css.Caption, css.DimLabel)
		line := widget.NewBox(widget.Row, e.c.cfg.Space(tokens.SpaceSM), 0)
		line.AppendAligned(who, true, widget.AlignCenter)
		line.AppendAligned(what, false, widget.AlignCenter)
		list.Append(line, false)
	}
	if o := e.was.Organizer; o.Address != "" {
		person(personName(o), t.Get("calendar-organizer"))
	}
	for _, g := range e.event.Guests {
		if g.Person.Address == e.was.Organizer.Address {
			continue
		}
		message, ok := answerMessages[g.Answer]
		if !ok {
			message = "calendar-answer-none"
		}
		person(personName(g.Person), t.Get(message))
	}
	e.row(symbolic.User, "calendar-event-people", list)
}

func (e *editor) flag(icon, message string, on bool, take func(bool)) {
	name := locale.T().Get(message)
	s := widget.NewSwitch(on)
	s.SetAccessibleName(name)
	s.OnChanged = take
	s.SetEnabled(!e.was.ReadOnly)
	line := widget.NewBox(widget.Row, e.c.cfg.Space(tokens.SpaceSM), 0)
	line.AddClass("calendar-field-line")
	line.AppendAligned(widget.NewLabel(e.c.cfg.Face(styling.Body), name, 0), true, widget.AlignCenter)
	line.AppendAligned(s, false, widget.AlignCenter)
	e.row(icon, message, line)
}

// addRest has what few events say.
func (e *editor) addRest() {
	link := e.text("calendar-event-link", e.event.URL, func(s string) { e.event.URL = strings.TrimSpace(s) })
	link.SetReadOnly(e.was.ReadOnly)
	e.row(symbolic.Link, "calendar-event-link", link)
	e.flag(symbolic.CircleDot, "calendar-event-busy", !e.event.Free, func(on bool) { e.event.Free = !on })
	e.flag(symbolic.Lock, "calendar-event-private", e.event.Privacy == ical.Private, func(on bool) {
		e.event.Privacy = ical.Public
		if on {
			e.event.Privacy = ical.Private
		}
	})
}

// lock keeps an event that cannot be changed as it is.
func (e *editor) lock() {
	e.title.SetReadOnly(true)
	e.place.SetReadOnly(true)
	e.note.SetReadOnly(true)
	e.when.setEnabled(false)
	e.repeat.SetEnabled(false)
	e.reminder.SetEnabled(false)
}

// keep has the event be as the fields say.
func (e *editor) keep() {
	switch {
	case e.was.ReadOnly:
	case !e.fresh():
		d, t := e.draft, locale.T()
		e.c.change(d, func() {
			e.c.cfg.Host.Offer(t.Get("calendar-event-kept"), t.Get("calendar-event-edit"), func() {
				e.c.openEditor(d, e.c.anchor(occurrenceID(d.was.Key)))
			})
		})
	case e.event.Summary != "":
		e.c.add(e.draft)
	}
}

// buttons are what can be done to the event as a whole.
func (e *editor) buttons() *widget.Box {
	var remove func()
	if !e.fresh() && !e.was.ReadOnly {
		remove = func() { e.c.remove(e.was) }
	}
	line := e.buttonRow(remove)
	if e.extent == brief {
		e.button(line, "calendar-event-more", func() {
			e.leave()
			e.c.openSheet(e.draft)
		}, css.Ghost)
	}
	line.Append(widget.NewSpacer(0, 0), true)
	switch {
	case e.was.ReadOnly:
		e.button(line, "calendar-close", e.leave, css.Outline)
	case e.fresh():
		e.button(line, "calendar-add", e.save, css.SuggestedAction)
	default:
		e.button(line, "calendar-save", e.save, css.SuggestedAction)
	}
	return line
}
