package client

import (
	"context"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// aroundLimit is how many mails, events, notes and files there are of a
	// person, and aroundAddresses how many of their addresses are asked for.
	aroundLimit     = 4
	aroundAddresses = 3
	// eventsLookedAt is how many events are asked for, of which some are over.
	eventsLookedAt = 20
)

// Mail is the mail of the user (mailapi.Client).
type Mail interface {
	From(ctx context.Context, addr string, f mailapi.Filter, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, error)
	Body(ctx context.Context, id int64) (mailapi.Body, error)
}

// MailWindow is the window of the mail (mailapi.App).
type MailWindow interface {
	Compose(ctx context.Context, m mailapi.NewMessage, token string) error
	Open(ctx context.Context, id int64, token string) error
}

// Events are those of the user (calendarapi.Client).
type Events interface {
	Search(ctx context.Context, words string, limit uint32) ([]calendarapi.Occurrence, error)
}

// EventWindow is the window of the calendar (calendarapi.App).
type EventWindow interface {
	NewEvent(ctx context.Context, d calendarapi.Draft, token string) error
	OpenEvent(ctx context.Context, k calendarapi.Key, token string) error
}

// Notes are those of the user (notesapi.Client).
type Notes interface {
	Search(ctx context.Context, words string, limit uint32) ([]notesapi.Entry, error)
}

// NoteWindow is the window of the notes (notesapi.App).
type NoteWindow interface {
	Open(ctx context.Context, id notesapi.ID, token string) error
}

// Around is the other programs, which know of people and do for them.
type Around struct {
	Mail        Mail
	MailWindow  MailWindow
	Events      Events
	EventWindow EventWindow
	Notes       Notes
	NoteWindow  NoteWindow
}

// trace is one thing of another program that is of a person.
type trace struct {
	icon, title, when string
	open              func(ctx context.Context) error
}

// around is what the other programs know of a person: their recent mail, the
// events to come, the notes that name them and the files they sent. What does not
// answer is not there.
type around struct {
	*widget.Box
	c *Client
	// gen counts the people, so that an answer about one that was left is dropped.
	gen int
}

func newAround(c *Client) *around {
	return &around{Box: widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceMD), 0), c: c}
}

// ask asks the other programs about a person.
func (a *around) ask(person contactsapi.Person) {
	a.gen++
	a.Clear()
	from, on, now := a.c.cfg.Around, mailboxes(person), a.c.cfg.now()
	on = on[:min(len(on), aroundAddresses)]
	if len(on) > 0 {
		a.part("contacts-recent-mail", func(ctx context.Context) ([]trace, error) { return mailOf(ctx, from, on, now) })
		a.part("contacts-coming-events", func(ctx context.Context) ([]trace, error) { return eventsOf(ctx, from, on, now) })
	}
	if person.Name != "" {
		a.part("contacts-notes-naming", func(ctx context.Context) ([]trace, error) { return notesOf(ctx, from, person.Name, now) })
	}
	if len(on) > 0 {
		a.part("contacts-files-sent", func(ctx context.Context) ([]trace, error) { return filesOf(ctx, from, on, now) })
	}
}

// part is a heading and what one program answers, in the place it has among the
// others whichever comes first.
func (a *around) part(name string, find func(ctx context.Context) ([]trace, error)) {
	cfg := a.c.cfg
	part := widget.NewBox(widget.Column, cfg.Space(tokens.Space2XS), 0)
	part.SetVisible(false)
	a.Append(part, false)
	gen := a.gen
	ask(a.c, find, func(found []trace, err error) {
		if err != nil {
			cfg.Log.Printf("contacts: %v", err)
			return
		}
		if gen != a.gen || len(found) == 0 {
			return
		}
		head := widget.NewLabel(cfg.Face(styling.Caption), locale.T().Get(name), 0)
		head.AddClass(css.CaptionHeading, css.DimLabel, "contacts-heading")
		part.Append(head, false)
		for _, t := range found {
			part.Append(a.c.trace(t), false)
		}
		part.SetVisible(true)
	})
}

func (c *Client) trace(t trace) widget.Widget {
	cfg := c.cfg
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	line.AppendAligned(cfg.Icon(t.icon), false, widget.AlignCenter)
	title := widget.NewLabel(cfg.Face(styling.Body), t.title, 0)
	title.SetEllipsize(widget.EllipsizeEnd)
	line.AppendAligned(title, true, widget.AlignCenter)
	when := widget.NewLabel(cfg.Face(styling.Caption), t.when, 0)
	when.AddClass(css.Caption, css.DimLabel, css.Numeric)
	line.AppendAligned(when, false, widget.AlignCenter)
	b := widget.NewButton(line, 0, 0)
	b.AddClass(css.Ghost, "contacts-line")
	b.SetAccessibleName(t.title + ", " + t.when)
	b.OnClick = func() { c.elsewhere(t.open) }
	return b
}

// elsewhere has another program do something.
func (c *Client) elsewhere(do func(ctx context.Context) error) {
	ask(c, func(ctx context.Context) (struct{}, error) { return struct{}{}, do(ctx) }, func(_ struct{}, err error) {
		if err != nil {
			c.failed(locale.T().Get("contacts-elsewhere-failed"), err, func() { c.elsewhere(do) })
		}
	})
}

func recent(seconds int64, now time.Time) string {
	return shelllocale.Desktop().Recent(time.Unix(seconds, 0).In(now.Location()), now)
}

// received is the last mail from any of addresses.
func received(ctx context.Context, m Mail, addresses []string, f mailapi.Filter) ([]mailapi.Summary, error) {
	var all []mailapi.Summary
	for _, address := range addresses {
		some, err := m.From(ctx, address, f, mailapi.Cursor{}, aroundLimit)
		if err != nil {
			return nil, err
		}
		all = append(all, some...)
	}
	slices.SortStableFunc(all, func(a, b mailapi.Summary) int { return int(b.Date - a.Date) })
	return all[:min(len(all), aroundLimit)], nil
}

func mailOf(ctx context.Context, from Around, addresses []string, now time.Time) ([]trace, error) {
	all, err := received(ctx, from.Mail, addresses, mailapi.Filter{})
	out := make([]trace, len(all))
	for i, m := range all {
		title := m.Subject
		if title == "" {
			title = m.Snippet
		}
		out[i] = trace{icon: symbolic.Mail, title: title, when: recent(m.Date, now), open: func(ctx context.Context) error { return from.MailWindow.Open(ctx, m.ID, "") }}
	}
	return out, err
}

func filesOf(ctx context.Context, from Around, addresses []string, now time.Time) ([]trace, error) {
	all, err := received(ctx, from.Mail, addresses, mailapi.Filter{Attachments: true})
	if err != nil {
		return nil, err
	}
	var out []trace
	for _, m := range all {
		body, err := from.Mail.Body(ctx, m.ID)
		if err != nil {
			return nil, err
		}
		for _, f := range body.Attachments {
			if f.ContentID == "" && f.Name != "" && len(out) < aroundLimit {
				out = append(out, trace{icon: symbolic.Paperclip, title: f.Name, when: recent(m.Date, now), open: func(ctx context.Context) error { return from.MailWindow.Open(ctx, m.ID, "") }})
			}
		}
	}
	return out, nil
}

func eventsOf(ctx context.Context, from Around, addresses []string, now time.Time) ([]trace, error) {
	var all []calendarapi.Occurrence
	for _, address := range addresses {
		some, err := from.Events.Search(ctx, address, eventsLookedAt)
		if err != nil {
			return nil, err
		}
		for _, o := range some {
			if !o.End.In(now.Location()).Before(now) && !slices.ContainsFunc(all, func(k calendarapi.Occurrence) bool { return k.Key == o.Key }) {
				all = append(all, o)
			}
		}
	}
	slices.SortStableFunc(all, func(a, b calendarapi.Occurrence) int {
		return a.Start.In(now.Location()).Compare(b.Start.In(now.Location()))
	})
	var out []trace
	for _, o := range all[:min(len(all), aroundLimit)] {
		at := o.Start.In(now.Location())
		when := shelllocale.Desktop().Date(at)
		if o.Start.Kind != calendarapi.Day {
			when = i18n.Detail(when, shelllocale.Desktop().Time(at))
		}
		out = append(out, trace{icon: symbolic.Calendar, title: o.Summary, when: when, open: func(ctx context.Context) error { return from.EventWindow.OpenEvent(ctx, o.Key, "") }})
	}
	return out, nil
}

func notesOf(ctx context.Context, from Around, name string, now time.Time) ([]trace, error) {
	all, err := from.Notes.Search(ctx, name, aroundLimit)
	out := make([]trace, len(all))
	for i, n := range all {
		out[i] = trace{icon: symbolic.FileText, title: n.Title, when: recent(time.Unix(0, n.Modified).Unix(), now), open: func(ctx context.Context) error { return from.NoteWindow.Open(ctx, n.ID, "") }}
	}
	return out, err
}
