package editing

import (
	"context"
	"strings"
	"sync"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/notes/digest"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// mentionTrigger is what everything in the apps of lys is offered after, and
// days.
const mentionTrigger = "@"

// offeredEach is how many of each kind are offered.
const offeredEach = 4

// People are the contacts (contactsapi.Client).
type People interface {
	Search(ctx context.Context, words string, limit uint32) ([]contactsapi.Summary, error)
}

// Events are the events of the calendar (calendarapi.Client).
type Events interface {
	Search(ctx context.Context, words string, limit uint32) ([]calendarapi.Occurrence, error)
}

// Calendar is the calendar of the user.
type Calendar interface {
	Todos
	Events
}

// kindIcons are the icons of what a link leads to in the apps of lys.
var kindIcons = map[link.Kind]string{
	link.Note:    symbolic.FileText,
	link.Contact: symbolic.User,
	link.Message: symbolic.Mail,
	link.Event:   symbolic.Calendar,
	link.Todo:    symbolic.ListChecks,
	link.Day:     symbolic.CalendarClock,
}

// linkIcon is the icon a link in the note from shows with, nil for one that
// leads out of the apps of lys.
func (d *Desk) linkIcon(l richtext.Link, from notesapi.ID) *widget.Icon {
	kind := link.Note
	if a, err := link.Parse(l.String()); err == nil {
		kind = a.Kind
	} else if _, ok := digest.Leads(l, from); !ok {
		return nil
	}
	icon, ok := kindIcons[kind]
	if !ok {
		return nil
	}
	return d.cfg.Icon(icon)
}

// mentioned is what is offered for some words, of each kind.
type mentioned struct {
	people []contactsapi.Summary
	events []calendarapi.Occurrence
	todos  []calendarapi.Task
	notes  []notesapi.Entry
}

// mention looks everywhere for words. What does not answer is left out.
func (n *Note) mention(ctx context.Context, words string) mentioned {
	cfg := n.desk.cfg
	var out mentioned
	var all sync.WaitGroup
	look := func(where string, search func() error) {
		all.Go(func() {
			if err := search(); err != nil {
				cfg.Log.Printf("notes: offer %s to link to: %v", where, err)
			}
		})
	}
	if words == "" {
		look("notes", func() (err error) {
			out.notes, err = cfg.Notes.List(ctx, notesapi.View{Kind: notesapi.All}, notesapi.Place{}, offeredEach)
			return err
		})
		all.Wait()
		return out
	}
	look("notes", func() (err error) {
		out.notes, err = cfg.Notes.Search(ctx, words, offeredEach)
		return err
	})
	if cfg.People != nil {
		look("people", func() (err error) {
			out.people, err = cfg.People.Search(ctx, words, offeredEach)
			return err
		})
	}
	if cfg.Calendar != nil {
		look("events", func() (err error) {
			out.events, err = cfg.Calendar.Search(ctx, words, offeredEach)
			return err
		})
		look("todos", func() (err error) {
			out.todos, err = cfg.Calendar.SearchTodos(ctx, words, offeredEach)
			return err
		})
	}
	all.Wait()
	return out
}

// offerMentions offers what the words that were typed mean: a day, people,
// events, todos and notes.
func (n *Note) offerMentions(typed string, show func([]widget.CommandGroup)) {
	days := n.dayItems(typed)
	ask(n.desk, func(ctx context.Context) (mentioned, error) { return n.mention(ctx, typed), nil }, func(found mentioned, _ error) {
		t := locale.T()
		item := func(kind link.Kind, name, about, id string) widget.CommandItem {
			return widget.CommandItem{Icon: n.desk.cfg.Icon(kindIcons[kind]), Label: name, Detail: about, OnSelect: func() { n.linkIn(link.Address{Kind: kind, ID: id}, name) }}
		}
		var people, events, todos, notes []widget.CommandItem
		for _, p := range found.people {
			about := p.Organization
			if about == "" {
				about = p.Email
			}
			people = append(people, item(link.Contact, p.Name, about, string(p.ID)))
		}
		for _, e := range found.events {
			events = append(events, item(link.Event, e.Summary, n.when(e.Start), e.UID))
		}
		for _, d := range found.todos {
			due := ""
			if !d.Todo.Due.IsZero() {
				due = n.when(d.Todo.Due)
			}
			todos = append(todos, item(link.Todo, d.Todo.Summary, due, d.UID))
		}
		for _, e := range found.notes {
			if e.ID != n.id {
				notes = append(notes, widget.CommandItem{Icon: n.desk.IconOf(e), Label: Called(e.Title), Detail: e.ID.Folder(), OnSelect: func() { n.linkTo(e) }})
			}
		}
		show([]widget.CommandGroup{
			{Heading: t.Get("notes-mention-days"), Items: days},
			{Heading: t.Get("notes-mention-people"), Items: people},
			{Heading: t.Get("notes-mention-events"), Items: events},
			{Heading: t.Get("notes-mention-todos"), Items: todos},
			{Heading: t.Get("notes-mention-notes"), Items: notes},
		})
	})
}

// dayItems offer the day that typed says, today for nothing, and, with a time,
// to be reminded then.
func (n *Note) dayItems(typed string) []widget.CommandItem {
	now := n.desk.cfg.Now()
	at := calendarapi.DayOf(now)
	if typed != "" {
		read := n.desk.cfg.Reader.Read(typed, now)
		if read.Start.IsZero() || strings.TrimSpace(read.Summary) != "" {
			return nil
		}
		at = read.Start
	}
	says := n.when(at)
	day := link.DayOf(at.In(now.Location()))
	items := []widget.CommandItem{{Icon: n.desk.cfg.Icon(kindIcons[link.Day]), Label: says, OnSelect: func() { n.linkIn(day, says) }}}
	if at.Kind == calendarapi.Day || n.desk.cfg.Calendar == nil {
		return items
	}
	return append(items, widget.CommandItem{Icon: n.desk.cfg.Icon(symbolic.Bell), Label: locale.T().Get("notes-remind-me", i18n.Str("when", says)), OnSelect: func() {
		about := n.about()
		n.linkIn(day, says)
		n.OnceKept(func() { n.remind(about, at) })
	}})
}

// about is what the line of the caret says, or the title of the note for
// nothing.
func (n *Note) about() string {
	b, _ := n.Text.CaretBlock()
	if text := strings.TrimSpace(strings.ReplaceAll(b.Text(), string(richtext.LineBreak), " ")); text != "" {
		return text
	}
	return n.title
}

// remind adds a todo to the calendar that says what, and that tells of itself
// at at.
func (n *Note) remind(what string, at calendarapi.Moment) {
	todo := calendarapi.Todo{Summary: what, Due: at, URL: AddressOf(n.id), Alarms: []calendarapi.Alarm{{At: at}}}
	ask(n.desk, func(ctx context.Context) (calendarapi.Changed, error) {
		return n.desk.cfg.Calendar.AddTodo(ctx, calendarapi.Place{}, todo, calendarapi.RemindAsGiven)
	}, func(made calendarapi.Changed, err error) {
		if err != nil {
			n.desk.cfg.Log.Printf("notes: %v", err)
			n.say(todoNotAdded)
			return
		}
		n.place.Toast(locale.T().Get("notes-reminder-added", i18n.Str("when", n.when(at))), func() { n.takeBack(richtext.Link{}, made.Undo) })
	})
}

// linkIn puts a link to a in the text, called name.
func (n *Note) linkIn(a link.Address, name string) {
	l, err := richtext.LinkTo(a.String())
	if err != nil {
		n.desk.cfg.Log.Printf("notes: link to %s: %v", a, err)
		return
	}
	n.Text.InsertLink(l, name)
}

// when says a moment as the user reads it.
func (n *Note) when(m calendarapi.Moment) string {
	at := m.In(n.desk.cfg.Now().Location())
	if m.Kind == calendarapi.Day {
		return shelllocale.Desktop().WeekdayDate(at)
	}
	return shelllocale.Desktop().WeekdayDateTime(at)
}
