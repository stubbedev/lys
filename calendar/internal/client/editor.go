package client

import (
	"context"
	"errors"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/calendar/wording"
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
	// words are read into a new event as if they were typed, once.
	words string
	// gone is that the event is no longer there to be changed.
	gone bool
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

// editor has the fields of an event, each changed in place.
type editor struct {
	form
	draft
	extent extent

	when   *whenField
	place  *widget.Entry
	repeat *repeatField
	// guests are the people to change, nil in another's event.
	guests   *guests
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
		if e.guests != nil && !e.guests.ready() {
			return
		}
		e.leave()
		e.keep()
	}
	e.slot = c.book.when(d.event.Start, d.event.End)

	e.name(styling.Subtitle, "calendar-new-event", func() string { return e.event.Summary }, e.titled)
	e.addProblem(d.was.Key)
	e.addInvitation()
	e.when = newWhenField(c, x, func() {
		e.chosen = true
		e.setWhen(e.when.when)
	})
	e.row(symbolic.Clock, "calendar-event-when", e.when.root)
	e.when.show(e.slot)
	says(&e.form, func() [2]calendarapi.Moment { return [...]calendarapi.Moment{e.event.Start, e.event.End} }, func(now [2]calendarapi.Moment) {
		e.when.show(c.book.when(now[0], now[1]))
	})
	e.place = e.text("calendar-event-where", func() string { return e.event.Location }, func(s string) { e.event.Location = s })
	e.row(symbolic.MapPin, "calendar-event-where", e.place)
	e.addCall()
	if x == brief {
		e.addLink(func() string {
			if e.event.URL == e.was.Call.URL {
				return ""
			}
			return e.event.URL
		}, func(string) func() { return nil })
	}
	e.addGuests()
	e.repeat = newRepeatField(&e.form, func() widget.Date { return c.dayOf(e.event.Start) }, func(rule string) { e.event.Rule = rule })
	e.repeat.row()
	e.reminder = e.choice("calendar-event-reminder", func(i int) { e.event.Alarms = reminded(e.event.Alarms, e.alarms, i) })
	e.row(symbolic.Bell, "calendar-event-reminder", e.reminder)
	calendars := e.calendars(func(k calendarapi.Calendar) bool { return k.Holds.Events }, func() calendarapi.CalendarID { return e.calendar }, func(id calendarapi.CalendarID) { e.calendar = id })
	calendars.SetEnabled(!d.was.ReadOnly)
	e.row(symbolic.Calendar, "calendar-event-calendar", calendars)
	tall := 0
	if x == whole {
		tall = wholeNoteH
	}
	e.addNote(func() string { return e.event.Description }, tall, func(s string) { e.event.Description = s })
	if x == whole {
		e.addRest()
	}
	e.fill()
	says(&e.form, func() string { return e.event.Rule }, e.repeat.show)
	says(&e.form, func() []calendarapi.Alarm { return e.event.Alarms }, func([]calendarapi.Alarm) { e.fillAlarms() })
	says(&e.form, e.wholeDays, func(bool) { e.fillAlarms() })
	if d.was.ReadOnly {
		e.lock()
	}
	if e.words != "" {
		e.title.SetText(e.words)
		e.words = ""
	}
	return e
}

// fill has the fields that depend on others show what the event has.
func (e *editor) fill() {
	defer e.fills()()
	e.repeat.show(e.event.Rule)
	e.fillAlarms()
}

func (e *editor) fillAlarms() {
	defer e.fills()()
	e.alarms = e.c.offerAlarms(e.reminder, e.event.Alarms, e.wholeDays())
}

func (e *editor) wholeDays() bool { return e.event.Start.Kind == calendarapi.Day }

func (e *editor) setWhen(when widget.EventWhen) {
	days := e.wholeDays()
	e.event.Start, e.event.End = moments(when, e.event.Start, e.event.End)
	if days != e.wholeDays() {
		e.event.Alarms = nil
		if e.fresh() {
			e.event.Alarms = e.c.newEventAlarms(e.event.Start)
		}
		e.fill()
	}
	if e.fresh() {
		e.c.draw(e.draft)
	}
	if e.guests != nil {
		e.guests.reckon()
	}
}

// titled takes the title, and of a new event the time, the place and the
// repetition that its words say.
func (e *editor) titled(text string) {
	e.event.Summary = strings.TrimSpace(text)
	if !e.fresh() {
		return
	}
	defer func() { e.c.draw(e.draft) }()
	now := e.c.cfg.Now().In(e.c.cfg.Zone)
	begun, _ := wording.DaysOf(e.slot)
	read := e.c.cfg.Reader.ReadOn(text, now, midnight(begun, e.c.cfg.Zone))
	when := e.slot
	if !read.Start.IsZero() {
		said := read.Event(now)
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
	parts := []string{title(read.Summary), e.c.words.When(e.when.when)}
	if read.Location != "" {
		parts = append(parts, read.Location)
	}
	if read.Rule != "" {
		parts = append(parts, e.c.words.Rule(read.Rule))
	}
	e.read(parts...)
}

// joinLead is how long before an event its call is what matters of it.
const joinLead = 10 * time.Minute

// joinable is whether the event is about to begin or not over yet.
func (e *editor) joinable() bool {
	now, zone := e.c.cfg.Now(), e.c.cfg.Zone
	return !now.Before(e.was.Event.Start.In(zone).Add(-joinLead)) && now.Before(e.was.Event.End.In(zone))
}

// addCall has a button to join the meeting an event links to.
func (e *editor) addCall() {
	part(&e.form, func() calendarapi.Call { return e.was.Call }, e.callLine)
}

func (e *editor) callLine(call calendarapi.Call) *widget.Box {
	if call.URL == "" {
		return nil
	}
	name := call.Service
	if u, err := url.Parse(call.URL); name == "" && err == nil {
		name = u.Host
	}
	b := widget.NewButton(widget.NewLabel(e.c.cfg.Face(styling.Body), locale.T().Get("calendar-join"), 0), 0, 0)
	class := css.Outline
	if e.joinable() {
		class = css.SuggestedAction
	}
	b.AddClass(class, css.Small)
	b.OnClick = func() { e.c.cfg.Host.OpenURI(call.URL) }
	service := widget.NewLabel(e.c.cfg.Face(styling.Body), name, 0)
	service.SetEllipsize(widget.EllipsizeEnd)
	line := widget.NewBox(widget.Row, e.c.cfg.Space(tokens.SpaceSM), 0)
	line.AddClass("calendar-field-line")
	line.AppendAligned(service, true, widget.AlignCenter)
	line.AppendAligned(b, false, widget.AlignCenter)
	return e.line(symbolic.Video, "calendar-event-call", line)
}

func (e *editor) flag(icon, message string, get func() bool, take func(bool)) {
	name := locale.T().Get(message)
	s := widget.NewSwitch(get())
	s.SetAccessibleName(name)
	s.OnChanged = func(on bool) {
		if !e.filling {
			take(on)
		}
	}
	says(&e.form, get, s.SetOn)
	s.SetEnabled(!e.was.ReadOnly)
	line := widget.NewBox(widget.Row, e.c.cfg.Space(tokens.SpaceSM), 0)
	line.AddClass("calendar-field-line")
	line.AppendAligned(widget.NewLabel(e.c.cfg.Face(styling.Body), name, 0), true, widget.AlignCenter)
	line.AppendAligned(s, false, widget.AlignCenter)
	e.row(icon, message, line)
}

// addRest has what few events say.
func (e *editor) addRest() {
	e.addAddress()
	e.flag(symbolic.CircleDot, "calendar-event-busy", func() bool { return !e.event.Free }, func(on bool) { e.event.Free = !on })
	e.flag(symbolic.Lock, "calendar-event-private", func() bool { return e.event.Privacy == ical.Private }, func(on bool) {
		e.event.Privacy = ical.Public
		if on {
			e.event.Privacy = ical.Private
		}
	})
}

// addAddress has what the event is about: a field for an address of the web,
// and for something in an app of lys the button that opens it, until that is
// taken away.
func (e *editor) addAddress() {
	address := func() string { return e.event.URL }
	ours := func() bool {
		_, ours := sayLink(e.event.URL)
		return ours
	}
	field := e.text("calendar-event-link", func() string {
		if ours() {
			return ""
		}
		return e.event.URL
	}, func(s string) { e.event.URL = strings.TrimSpace(s) })
	field.SetReadOnly(e.was.ReadOnly)
	row := e.line(symbolic.Link, "calendar-event-link", field)
	e.addLink(address, func(string) func() {
		if !ours() || e.was.ReadOnly {
			return nil
		}
		return func() {
			e.event.URL = ""
			row.SetVisible(true)
			e.c.focus(field)
		}
	})
	e.Append(row, false)
	row.SetVisible(!ours())
	says(&e.form, ours, func(ours bool) { row.SetVisible(!ours) })
}

// become has the fields show what the event is now, but those that say what is
// not kept yet.
func (e *editor) become(now calendarapi.Details) {
	e.form.become(func() {
		mine, was := e.event, e.was.Event
		e.event = rebased(mine, was, now.Event)
		if mine.Start != was.Start || mine.End != was.End {
			e.event.Start, e.event.End, e.event.Alarms = mine.Start, mine.End, mine.Alarms
		}
		if e.calendar == e.was.Calendar {
			e.calendar = now.Calendar
		}
		e.was, e.gone = now, false
	})
}

// refresh reads the event again, which closes the form of one that is gone.
func (e *editor) refresh() {
	if e.fresh() {
		return
	}
	c, was := e.c, e.was
	renew(c, &e.form, func(ctx context.Context) (calendarapi.Details, error) { return c.detailsNow(ctx, was) }, e.lost, e.become)
}

// lost keeps what was written of an event that is gone, and says so; a form that
// has nothing of its own goes with it.
func (e *editor) lost() {
	switch {
	case !e.changed():
		e.leave()
	case !e.gone:
		e.gone = true
		e.c.cfg.Host.Toast(locale.T().Get("calendar-event-gone"), nil)
	}
}

// detailsNow is what the event was is now. A series that was moved has the same
// day at another time; one that has that day no longer does not have the event.
func (c *Client) detailsNow(ctx context.Context, was calendarapi.Details) (calendarapi.Details, error) {
	now, err := one(c.cfg.Service.Details(ctx, []calendarapi.Key{was.Key}))
	if !was.Repeats || err != nil && !errors.Is(err, calendarapi.ErrNoSuchEntry) || err == nil && now.Repeats {
		return now, err
	}
	day := c.dayOf(was.Key.Time)
	times, err := c.cfg.Service.Occurrences(ctx, midnight(day, c.cfg.Zone), midnight(day.AddDays(1), c.cfg.Zone))
	if err != nil {
		return calendarapi.Details{}, err
	}
	at := slices.IndexFunc(times, func(o calendarapi.Occurrence) bool { return o.Key.Entry == was.Key.Entry })
	if at < 0 {
		return calendarapi.Details{}, calendarapi.ErrNoSuchEntry
	}
	return one(c.cfg.Service.Details(ctx, []calendarapi.Key{times[at].Key}))
}

// lock keeps an event that cannot be changed as it is.
func (e *editor) lock() {
	e.title.SetReadOnly(true)
	e.place.SetReadOnly(true)
	e.note.SetReadOnly(true)
	e.when.setEnabled(false)
	e.repeat.usual.SetEnabled(false)
	e.reminder.SetEnabled(false)
}

// keep has the event be as the fields say.
func (e *editor) keep() {
	if e.guests != nil && !e.guests.ready() {
		e.c.cfg.Host.Toast(sayUnread(e.guests.typed()), nil)
	}
	d, t := e.draft, locale.T()
	offer := func(message string) {
		e.c.cfg.Host.Offer(t.Get(message), t.Get("calendar-event-edit"), func() {
			e.c.openEditor(d, e.c.anchor(occurrenceID(d.was.Key)))
		})
	}
	switch {
	case e.was.ReadOnly:
	case e.gone:
		offer("calendar-event-gone")
	case !e.fresh():
		e.c.change(d, func() { offer("calendar-event-kept") })
	case e.event.Summary != "":
		e.c.add(e.draft)
	}
}

// buttons are what can be done to the event as a whole.
func (e *editor) buttons() *widget.Box {
	var remove func()
	if !e.fresh() && !e.was.ReadOnly {
		remove = func() {
			if !e.gone {
				e.c.remove(e.was)
			}
		}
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
	}
	return line
}
