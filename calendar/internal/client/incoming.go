package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/mail"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/mailheader"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/vcard"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

var errEmpty = errors.New("no event or todo in it")

// Files is the disk that calendars are read from and saved to.
type Files interface {
	Read(path string) ([]byte, error)
	Write(path string, data []byte) error
}

// Disk is the Files of the machine.
type Disk struct{}

// Read implements Files. It refuses what is larger than any calendar taken in.
func (Disk) Read(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // the file the user opened
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, calendarapi.MaxFile+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if len(b) > calendarapi.MaxFile {
		return nil, fmt.Errorf("read %s: it is larger than %d MiB", path, calendarapi.MaxFile>>20)
	}
	return b, nil
}

// Write implements Files.
func (Disk) Write(path string, data []byte) error {
	return atomicfile.Write(path, 0o644, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// dropPlace is where something was dropped: at a time, on a calendar, or on
// neither. Among the todos it begins one, in the list calendar.
type dropPlace struct {
	when     widget.EventWhen
	calendar calendarapi.CalendarID
	todos    bool
}

// openFiles takes in what files hold.
func (c *Client) openFiles(paths []string, at dropPlace) {
	for _, path := range paths {
		ask(c, func(context.Context) ([]byte, error) { return c.cfg.Files.Read(path) }, func(data []byte, err error) {
			if err != nil {
				c.failed(locale.T().Get("calendar-file-failed", i18n.Str("name", filepath.Base(path))), err, func() { c.openFiles([]string{path}, at) })
				return
			}
			c.take(filepath.Base(path), data, at)
		})
	}
}

// take takes in one file, by what it is: a calendar, a card of people to
// invite, or a message to make an event of.
func (c *Client) take(name string, data []byte, at dropPlace) {
	switch {
	case ical.Is(data):
		c.takeCalendar(name, data, at)
		return
	case vcard.Is(data):
		cards, err := vcard.Read(data)
		if err == nil {
			c.composeAs(seed{when: at.when, guests: guestsOfCards(cards)})
			return
		}
		c.cfg.Log.Printf("calendar: the cards of %s: %v", name, err)
	default:
		if s, ok := seedOfMail(data); ok {
			c.beginAt(s, at)
			return
		}
	}
	c.cfg.Host.Toast(locale.T().Get("calendar-file-unknown", i18n.Str("name", name)), nil)
}

func guestsOfCards(cards []vcard.Card) []calendarapi.Guest {
	var out []calendarapi.Guest
	for _, card := range cards {
		if len(card.Emails) > 0 {
			out = append(out, invited(calendarapi.Person{Name: card.DisplayName(), Address: card.Emails[0].Value}))
		}
	}
	return out
}

// seedOfMail is an event about a message, with who wrote it.
func seedOfMail(data []byte) (seed, bool) {
	head, _, err := mailheader.Split(data)
	if err != nil || head.Fields.Get("From") == "" {
		return seed{}, false
	}
	var s seed
	words := mime.WordDecoder{}
	subject := head.Fields.Get("Subject")
	if decoded, err := words.DecodeHeader(subject); err == nil {
		subject = decoded
	}
	s.title = subject
	if from, err := mail.ParseAddress(head.Fields.Get("From")); err == nil {
		s.guests = []calendarapi.Guest{invited(calendarapi.Person{Name: from.Name, Address: from.Address})}
	}
	return s, true
}

// takeCalendar adds what a calendar's file has, or shows the invitation it
// is, or hands on an answer to one.
func (c *Client) takeCalendar(name string, data []byte, at dropPlace) {
	read, err := ical.Read(data, c.cfg.Zone)
	if err == nil && len(read.Entries()) == 0 {
		err = errEmpty
	}
	if err != nil {
		c.cfg.Log.Printf("calendar: %s: %v", name, err)
		c.cfg.Host.Toast(locale.T().Get("calendar-file-unknown", i18n.Str("name", name)), nil)
		return
	}
	switch read.Method() {
	case "", ical.Publish:
		c.importTo(name, data, at.calendar)
	case ical.Request:
		c.openInvitation(name, data)
	default:
		c.receive(name, data)
	}
}

func (c *Client) receive(name string, data []byte) {
	ask(c, func(ctx context.Context) (struct{}, error) { return struct{}{}, c.cfg.Service.Receive(ctx, data) },
		func(_ struct{}, err error) {
			switch {
			case errors.Is(err, calendarapi.ErrNoSuchEntry):
				c.cfg.Host.Toast(locale.T().Get("calendar-received-unknown"), nil)
			case err != nil:
				c.failed(locale.T().Get("calendar-file-failed", i18n.Str("name", name)), err, func() { c.receive(name, data) })
			default:
				c.reread()
				c.cfg.Host.Toast(locale.T().Get("calendar-received"), nil)
			}
		})
}

// importTo adds what a file has to a calendar, asking which where there are
// several.
func (c *Client) importTo(name string, data []byte, to calendarapi.CalendarID) {
	t := locale.T()
	if to == "" {
		takes := slices.DeleteFunc(slices.Clone(c.calendars), func(k calendarapi.Calendar) bool { return k.ReadOnly })
		switch len(takes) {
		case 0:
			c.cfg.Host.Toast(t.Get("calendar-no-calendar"), nil)
		case 1:
			c.importTo(name, data, takes[0].ID)
		default:
			c.cfg.Host.Choose(t.Get("calendar-import-to", i18n.Str("name", name)), mapped(takes, func(k calendarapi.Calendar) string { return k.Look.Name }),
				func(i int) { c.importTo(name, data, takes[i].ID) })
		}
		return
	}
	ask(c, func(ctx context.Context) (calendarapi.Imported, error) { return c.cfg.Service.Import(ctx, to, data) },
		func(done calendarapi.Imported, err error) {
			if err != nil {
				c.failed(t.Get("calendar-file-failed", i18n.Str("name", name)), err, func() { c.importTo(name, data, to) })
				return
			}
			c.history.Add(t.Get("calendar-imported", i18n.Int("count", done.Entries)), done.Undo)
			c.reread()
		})
}

func (c *Client) importFiles() {
	c.cfg.Host.ChooseFiles(locale.T().Get("calendar-import"), func(paths []string) { c.openFiles(paths, dropPlace{}) })
}

// exportCalendar saves one of the calendars as a file.
func (c *Client) exportCalendar() {
	if len(c.calendars) == 0 {
		return
	}
	all := slices.Clone(c.calendars)
	c.cfg.Host.Choose(locale.T().Get("calendar-export-which"), mapped(all, func(k calendarapi.Calendar) string { return k.Look.Name }),
		func(i int) { c.export(all[i]) })
}

func (c *Client) export(k calendarapi.Calendar) {
	name := strings.ReplaceAll(k.Look.Name, string(filepath.Separator), "-") + ical.Extension
	c.cfg.Host.SaveFile(locale.T().Get("calendar-export"), name, func(path string) { c.exportInto(k, path) })
}

func (c *Client) exportInto(k calendarapi.Calendar, path string) {
	name := i18n.Str("name", filepath.Base(path))
	ask(c, func(ctx context.Context) (struct{}, error) {
		data, err := c.cfg.Service.Export(ctx, k.ID)
		if err != nil {
			return struct{}{}, err
		}
		return struct{}{}, c.cfg.Files.Write(path, data)
	}, func(_ struct{}, err error) {
		if err != nil {
			c.failed(locale.T().Get("calendar-export-failed", name), err, func() { c.exportInto(k, path) })
			return
		}
		c.cfg.Host.Toast(locale.T().Get("calendar-exported", name), nil)
	})
}

// subscribe follows the calendar at an address, once the user agrees: a page
// on the web can ask for one too.
func (c *Client) subscribe(address string) {
	t := locale.T()
	c.cfg.Host.Choose(t.Get("calendar-subscribe-to", i18n.Str("address", address)), []string{t.Get("calendar-subscribe")}, func(int) {
		c.subscribeTo(address)
	})
}

func (c *Client) subscribeTo(address string) {
	ask(c, func(ctx context.Context) (calendarapi.AddedCalendar, error) {
		return c.cfg.Service.AddCalendar(ctx, calendarapi.NewCalendar{Kind: calendarapi.Subscription, Place: address})
	}, func(done calendarapi.AddedCalendar, err error) {
		c.settled("calendar-subscribed", done.Undo, err, func() { c.subscribeTo(address) })
		if err == nil {
			c.readCalendars()
		}
	})
}

// beginAt begins an event, or a todo where todos are.
func (c *Client) beginAt(s seed, at dropPlace) {
	if at.todos {
		c.composeTodo(at.calendar, c.todoOf(s))
		return
	}
	s.when = at.when
	c.composeAs(s)
}

// todoOf is the todo that s begins.
func (c *Client) todoOf(s seed) calendarapi.Todo {
	if s.words != "" {
		return c.cfg.Reader.Read(s.words, c.cfg.Now().In(c.cfg.Zone)).Todo()
	}
	return calendarapi.Todo{Summary: s.title, URL: s.link, Description: s.note}
}

// seedOfLinks is about the first of links, with the others in its note.
func seedOfLinks(links []transfer.Link) seed {
	s := seed{title: links[0].Title}
	if link.Safe(links[0].Address) {
		s.link = links[0].Address
	}
	s.note = strings.Join(mapped(links[1:], func(l transfer.Link) string { return strings.TrimSpace(l.Title + "\n" + l.Address) }), "\n\n")
	return s
}

// dropped are the kinds of data the window takes, the most telling first.
var dropped = append([]string{mediatype.TitledLink, mediatype.Calendar, mediatype.Mail, mediatype.VCard, mediatype.URIList}, transfer.TextMimes()...)

// takeDrop takes in data dropped on the window; words are read as those of a
// new event are.
func (c *Client) takeDrop(kind string, data []byte, at dropPlace) {
	switch {
	case kind == mediatype.URIList:
		c.openFiles(transfer.FilePaths(transfer.ParseURIList(data)), at)
	case transfer.IsTextMime(kind):
		c.beginAt(seed{words: strings.Join(strings.Fields(string(data)), " ")}, at)
	case kind == mediatype.TitledLink:
		paths, links := transfer.SplitFiles(transfer.ParseLinks(data))
		c.openFiles(paths, at)
		if len(links) > 0 {
			c.beginAt(seedOfLinks(links), at)
		}
	default:
		c.take(locale.T().Get("calendar-dropped"), data, at)
	}
}

// accepts is the first of the types taken that is offered, "" for none and for
// a todo of this window, which moves only where todoMime is looked for.
func accepts(offered, taken []string) string {
	if slices.Contains(offered, todoMime) {
		return ""
	}
	return transfer.Pick(taken, func(kind string) bool { return slices.Contains(offered, kind) })
}

// viewDrop is the views with things dropped on their days.
type viewDrop struct {
	*widget.Box
	c *Client
}

// DragEnter implements widget.DragEnterer.
func (d *viewDrop) DragEnter(mimes []string, _ widget.Point) string { return accepts(mimes, dropped) }

// Drop implements widget.Dropper.
func (d *viewDrop) Drop(kind string, data []byte, p widget.Point) {
	d.c.takeDrop(kind, data, dropPlace{when: d.c.views.whenAt(p), todos: d.c.views.kind == todosView})
}

// begins are the kinds of data that a todo is made of.
var begins = append([]string{mediatype.TitledLink, mediatype.Mail}, transfer.TextMimes()...)

// todoDrop is the row of a list of todos, "" for the usual one, that begins one
// of what is dropped on it.
type todoDrop struct {
	*widget.Box
	c    *Client
	into calendarapi.CalendarID
}

// DragEnter implements widget.DragEnterer.
func (d *todoDrop) DragEnter(mimes []string, _ widget.Point) string {
	return accepts(mimes, begins)
}

// Drop implements widget.Dropper.
func (d *todoDrop) Drop(kind string, data []byte, _ widget.Point) {
	d.c.takeDrop(kind, data, dropPlace{calendar: d.into, todos: true})
}

// calendarDrop is the row of a calendar that calendars are dropped into.
type calendarDrop struct {
	*widget.Box
	c  *Client
	to calendarapi.CalendarID
}

// DragEnter implements widget.DragEnterer.
func (d *calendarDrop) DragEnter(mimes []string, _ widget.Point) string {
	return accepts(mimes, []string{mediatype.Calendar, mediatype.URIList})
}

// Drop implements widget.Dropper.
func (d *calendarDrop) Drop(kind string, data []byte, _ widget.Point) {
	d.c.takeDrop(kind, data, dropPlace{calendar: d.to})
}
