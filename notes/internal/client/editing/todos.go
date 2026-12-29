package editing

import (
	"context"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

const todoNotAdded = "notes-todo-not-added"

// Todos are the todos of the calendar (calendarapi.Client).
type Todos interface {
	AddTodo(ctx context.Context, at calendarapi.Place, t calendarapi.Todo) (calendarapi.Changed, error)
	Todos(ctx context.Context, keys []calendarapi.Key) ([]calendarapi.Task, error)
	Undo(ctx context.Context, t calendarapi.Token) (calendarapi.Token, error)
}

// Dated reports whether the caret is in an item to do that says when, and is no
// todo of the calendar yet.
func (n *Note) Dated() bool {
	_, ok := n.dated()
	return ok
}

// dated is the item the caret is in as a todo.
func (n *Note) dated() (calendarapi.Todo, bool) {
	b, _ := n.Text.CaretBlock()
	if n.desk.cfg.Todos == nil || !open(b) {
		return calendarapi.Todo{}, false
	}
	t := n.desk.cfg.Reader.Read(b.Text(), n.desk.cfg.Now()).Todo()
	return t, !t.Due.IsZero() && t.Summary != ""
}

// open reports an item that is to be done, without a link in it.
func open(b richtext.Block) bool {
	return b.Kind == richtext.Task && !b.Done && !slices.ContainsFunc(b.Spans, func(s richtext.Span) bool { return !s.Style.Link.IsZero() })
}

// offerTodo offers an item that says when, once it is written, to the calendar.
// The same words are offered once.
func (n *Note) offerTodo() {
	b, atEnd := n.Text.CaretBlock()
	t, ok := n.dated()
	if _, before := n.offered[b.Text()]; !ok || !atEnd || before {
		return
	}
	n.offered[b.Text()] = struct{}{}
	n.Text.Suggest(utf8.RuneCountInString(b.Text()), widget.CommandItem{
		Label:    locale.T().Get("notes-offer-todo", i18n.Str("when", n.when(t.Due))),
		Icon:     n.desk.cfg.Icon(symbolic.CalendarClock),
		OnSelect: n.AddTodo,
	})
}

func (n *Note) when(m calendarapi.Moment) string {
	at := m.In(n.desk.cfg.Now().Location())
	if m.Kind == calendarapi.Day {
		return shelllocale.Desktop().WeekdayDate(at)
	}
	return shelllocale.Desktop().WeekdayDateTime(at)
}

// AddTodo adds the item the caret is in to the calendar as a todo that links to
// the note, and links the item to it.
func (n *Note) AddTodo() {
	if n.id == "" {
		n.born = append(n.born, n.AddTodo)
		n.save()
		return
	}
	t, ok := n.dated()
	if !ok {
		return
	}
	t.URL = AddressOf(n.id)
	b, _ := n.Text.CaretBlock()
	text := b.Text()
	type added struct {
		link richtext.Link
		undo calendarapi.Token
	}
	ask(n.desk, func(ctx context.Context) (added, error) {
		made, err := n.desk.cfg.Todos.AddTodo(ctx, calendarapi.Place{}, t)
		if err != nil {
			return added{}, err
		}
		tasks, err := n.desk.cfg.Todos.Todos(ctx, []calendarapi.Key{made.Key})
		if err != nil {
			return added{undo: made.Undo}, err
		}
		if len(tasks) != 1 {
			return added{undo: made.Undo}, fmt.Errorf("the todo %q: %w", t.Summary, calendarapi.ErrNoSuchEntry)
		}
		l, err := richtext.LinkTo(link.Address{Kind: link.Todo, ID: tasks[0].UID}.String())
		return added{link: l, undo: made.Undo}, err
	}, func(a added, err error) {
		if err != nil {
			n.desk.cfg.Log.Printf("notes: %v", err)
		}
		if a.undo == "" {
			n.say(todoNotAdded)
			return
		}
		if !a.link.IsZero() {
			n.Text.LinkBlock(func(b richtext.Block) bool { return open(b) && b.Text() == text }, a.link)
		}
		n.place.Toast(locale.T().Get("notes-todo-added"), func() { n.takeBack(a.link, a.undo) })
	})
}

// takeBack takes the todo of l out of the calendar, and its link out of the
// note.
func (n *Note) takeBack(l richtext.Link, undo calendarapi.Token) {
	ask(n.desk, func(ctx context.Context) (calendarapi.Token, error) { return n.desk.cfg.Todos.Undo(ctx, undo) }, func(_ calendarapi.Token, err error) {
		if err != nil {
			n.desk.cfg.Log.Printf("notes: %v", err)
			n.say("notes-undo-failed")
			return
		}
		if l.IsZero() {
			return
		}
		n.Text.LinkBlock(func(b richtext.Block) bool {
			return b.Kind == richtext.Task && slices.ContainsFunc(b.Spans, func(s richtext.Span) bool { return s.Style.Link == l })
		}, richtext.Link{})
	})
}
