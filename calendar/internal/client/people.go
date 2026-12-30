package client

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/calendar/wording"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/personcard"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/offloop"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/mail/recipients"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// timesToMeet is how many times that suit all are offered, of those in
	// the days that are looked through.
	timesToMeet  = 3
	lookThrough  = 14
	peopleApart  = ", "
	busyIDPrefix = "busy:"
)

// Contacts are the people the user knows; a contactsapi.Client has them.
type Contacts interface {
	recipients.People
	personcard.Book
}

var answerMessages = map[ical.Answer]string{
	ical.Accepted: "calendar-answer-accepted", ical.Declined: "calendar-answer-declined", ical.Tentative: "calendar-answer-tentative",
}

// MailWindow is the window of the mail; a mailapi.App asks it.
type MailWindow interface {
	Compose(ctx context.Context, m mailapi.NewMessage, token string) error
}

// writeTo begins a mail to somebody.
func (c *Client) writeTo(who contactsapi.Mailbox) {
	offloop.Call(c.ctx, c.cfg.Host, callTimeout, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, c.cfg.MailWindow.Compose(ctx, mailapi.NewMessage{To: []string{mailto.Format([]mailapi.Address{{Name: who.Name, Addr: who.Address}})}}, "")
	}, func(_ struct{}, err error) {
		if err != nil {
			c.cfg.Log.Printf("calendar: %v", err)
			c.cfg.Host.Toast(locale.T().Get("calendar-mail-failed"), nil)
		}
	})
}

// over is name, which is of p, with their card over it.
func (c *Client) over(name widget.Widget, p calendarapi.Person) widget.Widget {
	return c.cards.Over(name, contactsapi.Mailbox{Name: p.Name, Address: p.Address})
}

func personName(p calendarapi.Person) string {
	if p.Name != "" {
		return p.Name
	}
	return p.Address
}

// guests are the people of an event, and when they can come.
type guests struct {
	e     *editor
	field *recipients.Field
	// can says who of them cannot come then.
	can   *widget.Label
	find  *widget.Button
	times *widget.Box
	// of is whom and which days busy is of, while it was asked for and once it
	// is known.
	of   busyOf
	busy []calendarapi.Busy
	// failed is why that is not known.
	failed error
	known  bool
}

// meeting is who meets when.
type meeting struct {
	people   string
	from, to calendarapi.Moment
}

// busyOf is what is asked of when people are busy.
type busyOf struct {
	people   string
	from, to time.Time
}

// addGuests has the people of an event: of the user's own to change, of
// another's to see.
func (e *editor) addGuests() {
	if !e.was.Mine {
		e.listGuests()
		return
	}
	cfg, t := e.c.cfg, locale.T()
	g := &guests{e: e}
	name := t.Get("calendar-event-people")
	g.field = recipients.New(recipients.Config{
		Metrics: cfg.Metrics,
		Words: recipients.Words{
			Name: name, Suggestions: t.Get("calendar-people-suggestions"),
			Remove: func(who string) string { return t.Get("calendar-people-remove", i18n.Str("who", who)) },
		},
		Life: e.c.ctx, Loop: cfg.Host, Log: cfg.Log, People: cfg.Contacts, Names: e.c.called,
		Popover: func(anchor widget.Boundser, content widget.Widget, closed func()) (func(), error) {
			return widget.OpenPopover(g.field.Root, anchor, content, widget.PopoverOptions{NoGrab: true, Align: widget.PopoverStart, Gap: widget.PopoverGap(), OnClosed: closed}), nil
		},
		Menu:    func(mailapi.Address) []widget.MenuItem { return nil },
		Label:   e.guestLabel,
		Changed: g.show,
		Picked:  g.changed,
		Toast:   cfg.Host.Toast,
	}, addressesOf(e.event.Guests))
	g.field.Input.SetPlaceholder(name)
	g.field.Input.OnActivate = func(string) { e.save() }
	g.can = widget.NewLabel(cfg.Face(styling.Caption), "", 0)
	g.can.AddClass(css.Caption, css.DimLabel, "calendar-people-can")
	g.can.SetWrap(true)
	g.find = widget.NewButton(widget.NewLabel(cfg.Face(styling.Body), t.Get("calendar-find-time"), 0), 0, 0)
	g.find.AddClass(css.Ghost, css.Small, "calendar-people-find")
	g.find.OnClick = g.findTime
	g.times = widget.NewBox(widget.Column, 0, 0)
	column := widget.NewBox(widget.Column, cfg.Space(tokens.Space2XS), 0)
	column.AddClass("calendar-people")
	column.Append(g.field.Root, false)
	column.Append(g.can, false)
	column.AppendAligned(g.find, false, widget.AlignStart)
	column.Append(g.times, false)
	e.row(symbolic.User, "calendar-event-people", column)
	e.guests = g
	g.reckon()
	says(&e.form, func() []calendarapi.Guest { return e.event.Guests }, func(now []calendarapi.Guest) { g.field.Choose(addressesOf(now)) })
	says(&e.form, func() meeting {
		return meeting{strings.Join(g.addresses(), peopleApart), e.event.Start, e.event.End}
	}, func(meeting) { g.reckon() })
}

func addressesOf(of []calendarapi.Guest) []mailapi.Address {
	var out []mailapi.Address
	for _, g := range of {
		if g.Person.Address != "" {
			out = append(out, mailapi.Address{Name: g.Person.Name, Addr: g.Person.Address})
		}
	}
	return out
}

// guestOf is the guest at an address among of.
func guestOf(of []calendarapi.Guest, address string) (calendarapi.Guest, bool) {
	at := slices.IndexFunc(of, func(g calendarapi.Guest) bool { return address != "" && strings.EqualFold(g.Person.Address, address) })
	if at < 0 {
		return calendarapi.Guest{}, false
	}
	return of[at], true
}

// invited is a guest who has not answered yet.
func invited(p calendarapi.Person) calendarapi.Guest {
	return calendarapi.Guest{Person: p, Answer: ical.AnswerNeeded, Role: ical.RoleRequired, Type: ical.Individual}
}

// guestsAt are the guests of chosen, as they were in was if they were in it,
// and those of was who have no address to be chosen by.
func guestsAt(was []calendarapi.Guest, chosen []mailapi.Address) []calendarapi.Guest {
	var out []calendarapi.Guest
	for _, g := range was {
		if g.Person.Address == "" {
			out = append(out, g)
		}
	}
	for _, a := range chosen {
		if _, twice := guestOf(out, a.Addr); twice {
			continue
		}
		g, ok := guestOf(was, a.Addr)
		if !ok {
			g = invited(calendarapi.Person{Name: a.Name, Address: a.Addr})
		}
		out = append(out, g)
	}
	return out
}

// guestLabel is a guest by name, with what they answered.
func (e *editor) guestLabel(a mailapi.Address) string {
	name := personName(calendarapi.Person{Name: a.Name, Address: a.Addr})
	g, _ := guestOf(e.was.Event.Guests, a.Addr)
	if message, ok := answerMessages[g.Answer]; ok {
		return name + " · " + locale.T().Get(message)
	}
	return name
}

func (g *guests) changed() {
	e := g.e
	now := guestsAt(e.was.Event.Guests, g.field.Chosen())
	if slices.Equal(now, e.event.Guests) {
		return
	}
	e.event.Guests = now
	g.reckon()
}

// addresses are where those who are invited are asked for.
func (g *guests) addresses() []string {
	return mapped(addressesOf(g.e.event.Guests), func(a mailapi.Address) string { return a.Addr })
}

// nameAt is the guest at an address by name, and the user for none.
func (g *guests) nameAt(address string) string {
	who, ok := guestOf(g.e.event.Guests, address)
	if !ok {
		return address
	}
	return g.e.c.called.Of(address, personName(who.Person))
}

// ready makes a guest of what is typed. It is false for what reads as no
// address, which the field says then.
func (g *guests) ready() bool {
	g.field.Settle()
	typed := g.typed()
	if typed == "" {
		return true
	}
	g.can.SetText(sayUnread(typed))
	g.can.SetVisible(true)
	return false
}

func (g *guests) typed() string { return strings.TrimSpace(g.field.Input.Text()) }

func sayUnread(typed string) string {
	return locale.T().Get("calendar-people-unread", i18n.Str("text", typed))
}

// reckon finds out when the guests are busy on the days of the event, and
// shows it once that is known.
func (g *guests) reckon() {
	e, people := g.e, g.addresses()
	g.times.Clear()
	g.find.SetVisible(len(people) > 0 && !e.wholeDays())
	if len(people) == 0 {
		g.of, g.known = busyOf{}, false
		g.can.SetVisible(false)
		e.c.book.beside(nil)
		return
	}
	zone := e.c.cfg.Zone
	first, last := wording.DaysOf(e.when.when)
	of := busyOf{people: strings.Join(people, peopleApart), from: midnight(first, zone), to: midnight(last.AddDays(1), zone)}
	if of.to.Sub(of.from) > calendarapi.MaxRange {
		of.to = of.from.Add(calendarapi.MaxRange)
	}
	if of == g.of {
		g.show()
		return
	}
	g.of, g.known = of, false
	g.show()
	ask(e.c, func(ctx context.Context) ([]calendarapi.Busy, error) {
		return e.c.cfg.Service.Busy(ctx, people, of.from, of.to)
	},
		func(busy []calendarapi.Busy, err error) {
			if of != g.of || e.over {
				return
			}
			if err != nil {
				e.c.cfg.Log.Printf("calendar: %v", err)
			}
			g.busy, g.failed, g.known = busy, err, true
			g.show()
		})
}

// show shows, once it is known, when the guests are busy: beside the event in the view of its
// day, and in words who of them cannot come.
func (g *guests) show() {
	g.can.SetVisible(g.known)
	if !g.known {
		return
	}
	if g.failed != nil {
		g.can.SetText(sayUnknown(mapped(g.addresses(), g.nameAt)))
		return
	}
	g.e.c.book.beside(g.beside(g.busy))
	g.can.SetText(g.sayWho(g.busy))
}

func sayUnknown(who []string) string {
	return locale.T().Get("calendar-people-unknown", i18n.Str("who", strings.Join(who, peopleApart)))
}

func spansOf(b calendarapi.Busy, zone *time.Location) []span {
	return mapped(b.Taken, func(t calendarapi.Taken) span {
		return span{time.Unix(t.Start, 0).In(zone), time.Unix(t.End, 0).In(zone)}
	})
}

// beside is when the guests are busy, as a view of days shows it.
func (g *guests) beside(busy []calendarapi.Busy) []widget.Event {
	var out []widget.Event
	for _, b := range busy {
		for _, s := range spansOf(b, g.e.c.cfg.Zone) {
			out = append(out, widget.Event{
				ID: widget.EventID(busyIDPrefix + b.Address + s.from.String()), When: widget.EventTimes{Start: s.from, End: s.to},
				Title: g.nameAt(b.Address), State: widget.EventBusy, Fixed: true,
			})
		}
	}
	return out
}

// sayWho says who of the guests is busy at the time of the event, and of whom
// that is not known.
func (g *guests) sayWho(busy []calendarapi.Busy) string {
	zone := g.e.c.cfg.Zone
	from, to := g.e.event.Start.In(zone), g.e.event.End.In(zone)
	var taken, unknown []string
	for _, b := range busy {
		switch {
		case b.Error != "":
			unknown = append(unknown, g.nameAt(b.Address))
		case slices.ContainsFunc(spansOf(b, zone), func(s span) bool { return s.from.Before(to) && from.Before(s.to) }):
			taken = append(taken, g.nameAt(b.Address))
		}
	}
	t := locale.T()
	var said []string
	if len(taken) > 0 {
		said = append(said, t.Get("calendar-people-busy", i18n.Int("count", int64(len(taken))), i18n.Str("who", strings.Join(taken, peopleApart))))
	}
	if len(unknown) > 0 {
		said = append(said, sayUnknown(unknown))
	}
	if len(said) == 0 {
		return t.Get("calendar-people-free")
	}
	return strings.Join(said, " ")
}

// findTime offers the first times that suit the user and all the guests.
func (g *guests) findTime() {
	e := g.e
	when, ok := e.when.when.(widget.EventTimes)
	if !ok {
		return
	}
	now := e.c.cfg.Now().In(e.c.cfg.Zone)
	from := midnight(widget.DateOf(when.Start), e.c.cfg.Zone)
	if from.Before(now) {
		from = now
	}
	until := from.AddDate(0, 0, lookThrough)
	people := append([]string{""}, g.addresses()...)
	of := g.of
	ask(e.c, func(ctx context.Context) ([]calendarapi.Busy, error) {
		return e.c.cfg.Service.Busy(ctx, people, from, until)
	},
		func(busy []calendarapi.Busy, err error) {
			switch {
			case of != g.of || e.over:
			case err != nil:
				e.c.failed(locale.T().Get("calendar-find-time-failed"), err, g.findTime)
			default:
				var taken []span
				for _, b := range busy {
					taken = append(taken, spansOf(b, e.c.cfg.Zone)...)
				}
				g.offer(suiting(taken, e.c.cfg.Options.WorkHours, from, until, when.End.Sub(when.Start), timesToMeet))
			}
		})
}

func (g *guests) offer(times []span) {
	c := g.e.c
	g.times.Clear()
	if len(times) == 0 {
		none := widget.NewLabel(c.cfg.Face(styling.Caption), locale.T().Get("calendar-find-time-none"), 0)
		none.AddClass(css.Caption, css.DimLabel, "calendar-people-can")
		none.SetWrap(true)
		g.times.Append(none, false)
		return
	}
	for _, s := range times {
		when := widget.EventTimes{Start: s.from, End: s.to}
		b := widget.NewButton(widget.NewLabel(c.cfg.Face(styling.Body), c.words.When(when), 0), 0, 0)
		b.AddClass(css.Ghost, css.Small, "calendar-people-find")
		b.OnClick = func() {
			g.e.chosen = true
			g.e.when.show(when)
			g.e.setWhen(when)
		}
		g.times.AppendAligned(b, false, widget.AlignStart)
	}
}

// listGuests lists who comes to another's event.
func (e *editor) listGuests() {
	part(&e.form, func() []calendarapi.Guest { return e.event.Guests }, e.guestList)
}

func (e *editor) guestList(all []calendarapi.Guest) *widget.Box {
	if len(all) == 0 {
		return nil
	}
	t := locale.T()
	list := widget.NewBox(widget.Column, e.c.cfg.Space(tokens.Space2XS), 0)
	list.AddClass("calendar-people-list")
	person := func(p calendarapi.Person, note string) {
		who := widget.NewLabel(e.c.cfg.Face(styling.Body), "", 0)
		e.c.called.Tell(p.Address, personName(p), who.SetText)
		who.SetEllipsize(widget.EllipsizeEnd)
		what := widget.NewLabel(e.c.cfg.Face(styling.Caption), note, 0)
		what.AddClass(css.Caption, css.DimLabel)
		line := widget.NewBox(widget.Row, e.c.cfg.Space(tokens.SpaceSM), 0)
		name := widget.NewBox(widget.Column, 0, 0)
		name.AppendAligned(e.c.over(who, p), false, widget.AlignStart)
		line.AppendAligned(name, true, widget.AlignCenter)
		line.AppendAligned(what, false, widget.AlignCenter)
		list.Append(line, false)
	}
	if o := e.was.Organizer; o.Address != "" {
		person(o, t.Get("calendar-organizer"))
	}
	for _, g := range all {
		if g.Person.Address == e.was.Organizer.Address {
			continue
		}
		message, ok := answerMessages[g.Answer]
		if !ok {
			message = "calendar-answer-none"
		}
		person(g.Person, t.Get(message))
	}
	return e.line(symbolic.User, "calendar-event-people", list)
}
