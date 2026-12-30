// Package todofield is the field that a todo is written in, wherever one is
// added: it shows what it understood of the words as labels, each of which
// changes it.
package todofield

import (
	"maps"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/calendar/wording"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// Config is what the fields of a window are made of.
type Config struct {
	widgets.Metrics
	Words  wording.Words
	Reader quickadd.Reader
	// Lists are those that a todo can be added to, and Color is that of one.
	Lists func() []calendarapi.Calendar
	Color func(calendarapi.Calendar) render.Color
	// Menu opens a menu at a label.
	Menu func(at widget.Boundser, items []widget.MenuItem)
	// ChooseDay has the user pick a day of a month that opens at a label, nil
	// where the menu has no such entry.
	ChooseDay func(at widget.Boundser, from widget.Date, pick func(widget.Date))
	Focus     func(widget.Widget)
}

// Field is a field that a todo is written in. Where its Labels stand is for
// whoever has it.
type Field struct {
	*widget.Entry
	Labels *widget.FlowBox
	// Unlisted is whether the words name no list, for what is added to another
	// todo.
	Unlisted bool
	// OnRead is told that the labels are others, nil for nobody.
	OnRead func()

	cfg Config
	// literal are the words that mean nothing else, and chosen is what was
	// chosen instead of words.
	literal []string
	chosen  choices
}

// Reading is what is understood of the words in a field.
type Reading struct {
	// Todo and List are what the words say, "" for a list they do not name.
	Todo calendarapi.Todo
	List calendarapi.CalendarID
	// said are the words that were read, by what they are about.
	said map[quickadd.Meaning][]quickadd.Said
}

// choices are what was chosen at the labels of a field in the place of words,
// whose Meaning of has.
type choices struct {
	todo calendarapi.Todo
	list calendarapi.CalendarID
	of   map[quickadd.Meaning]bool
}

// New is a field called name. Enter hands add what is written, and Escape
// empties the field or does leave where nothing is, nil for what the window does.
func New(cfg Config, name string, add func(), leave func() bool) *Field {
	f := &Field{Entry: widget.NewEntry(cfg.Face(styling.Body), 0), Labels: NewLabels(cfg.Metrics), cfg: cfg}
	f.AddClass("calendar-todo-add")
	f.SetPlaceholder(locale.T().Get("calendar-todo-add"))
	f.SetAccessibleName(name)
	f.OnChanged = f.show
	f.OnActivate = func(string) { add() }
	f.OnEscape = func() bool {
		if f.Text() != "" {
			f.SetText("")
			return true
		}
		return leave != nil && leave()
	}
	f.Labels.SetVisible(false)
	return f
}

// Read is what is written, and what was chosen where it does not say otherwise.
func (f *Field) Read() Reading {
	var names []string
	ids := map[string]calendarapi.CalendarID{}
	if !f.Unlisted {
		for _, k := range f.cfg.Lists() {
			if _, twice := ids[k.Look.Name]; !twice {
				names = append(names, k.Look.Name)
				ids[k.Look.Name] = k.ID
			}
		}
	}
	entry := f.cfg.Reader.Among(names).Literally(f.literal...).Read(f.Text(), f.cfg.Words.Now().In(f.cfg.Words.Zone))
	r := Reading{Todo: entry.Todo(), List: ids[entry.List], said: map[quickadd.Meaning][]quickadd.Said{}}
	for _, s := range entry.Said {
		r.said[s.Meaning] = append(r.said[s.Meaning], s)
	}
	chose := func(m quickadd.Meaning) bool { return f.chosen.of[m] && len(r.said[m]) == 0 }
	if chose(quickadd.OfWhen) {
		r.Todo.Due = f.chosen.todo.Due
	}
	if chose(quickadd.OfRepeat) {
		r.Todo.Rule = f.chosen.todo.Rule
	}
	if chose(quickadd.OfPriority) {
		r.Todo.Priority = f.chosen.todo.Priority
	}
	if chose(quickadd.OfList) {
		r.List = f.chosen.list
	}
	return r
}

// Or is the todo that was read with the day and the priority of usual, where
// neither the words nor a choice say otherwise.
func (f *Field) Or(usual calendarapi.Todo) calendarapi.Todo {
	t := f.Read().Todo
	if t.Due.IsZero() && !f.chosen.of[quickadd.OfWhen] {
		t.Due = usual.Due
	}
	if t.Priority == 0 && !f.chosen.of[quickadd.OfPriority] {
		t.Priority = usual.Priority
	}
	return t
}

// show has the labels say what is understood, each of which changes it.
func (f *Field) show(text string) {
	if text == "" {
		f.literal, f.chosen = nil, choices{}
	}
	f.Labels.Clear()
	for _, s := range f.sayings(f.Read()) {
		f.Labels.Append(NewLabel(f.cfg.Metrics, s.Remark, func(at *widget.Button) { f.cfg.Menu(at, s.menu(at)) }))
	}
	f.Labels.SetVisible(f.Labels.Len() > 0)
	if f.OnRead != nil {
		f.OnRead()
	}
}

// saying is something that was understood, and the menu at it that changes it.
type saying struct {
	Remark
	menu func(at widget.Boundser) []widget.MenuItem
}

func (f *Field) sayings(r Reading) []saying {
	t := r.Todo
	var out []saying
	add := func(m quickadd.Meaning, says Remark, options func(at widget.Boundser) []widget.MenuItem) {
		out = append(out, saying{says, func(at widget.Boundser) []widget.MenuItem {
			items := options(at)
			if len(r.said[m]) == 0 {
				return items
			}
			if len(items) > 0 {
				items = append(items, widget.MenuSeparator())
			}
			return append(items, widget.MenuItem{Label: locale.T().Get("calendar-todo-literal"), OnClick: func() { f.leave(r.said[m]) }})
		}})
	}
	nothing := func(widget.Boundser) []widget.MenuItem { return nil }
	if t.Location != "" {
		add(quickadd.OfPlace, PlaceRemark(t.Location), nothing)
	}
	if t.Rule != "" {
		add(quickadd.OfRepeat, f.cfg.RuleRemark(t.Rule), func(widget.Boundser) []widget.MenuItem {
			return f.cfg.RulesMenu(t.Rule, func(rule string) {
				f.choose(quickadd.OfRepeat, r, func(to *choices) { to.todo.Rule = rule })
			})
		})
	}
	if l := LevelOf(t.Priority); l != None {
		add(quickadd.OfPriority, LevelRemark(l), func(widget.Boundser) []widget.MenuItem {
			return f.cfg.LevelsMenu(l, func(l Level) {
				f.choose(quickadd.OfPriority, r, func(to *choices) { to.todo.Priority = l.Priority(t.Priority) })
			})
		})
	}
	for _, name := range t.Categories {
		add(quickadd.OfCategory, TagRemark(name), nothing)
	}
	for _, k := range f.cfg.Lists() {
		if k.ID == r.List {
			add(quickadd.OfList, ListRemark(k.Look.Name, f.cfg.Color(k)), func(widget.Boundser) []widget.MenuItem {
				return f.cfg.ListsMenu(r.List, func(id calendarapi.CalendarID) {
					f.choose(quickadd.OfList, r, func(to *choices) { to.list = id })
				})
			})
		}
	}
	if !t.Due.IsZero() {
		add(quickadd.OfWhen, f.cfg.DayRemark(t.Due), func(at widget.Boundser) []widget.MenuItem {
			return f.cfg.DaysMenu(t, at, func(day widget.Date) {
				f.choose(quickadd.OfWhen, r, func(to *choices) { to.todo.Due = f.cfg.Moved(t, day).Due })
			})
		})
	}
	return out
}

// Moved is t planned on day at the time it has, or on none for the zero day.
func (c Config) Moved(t calendarapi.Todo, day widget.Date) calendarapi.Todo {
	if day.IsZero() {
		return t.PlannedAt(calendarapi.Moment{})
	}
	return t.PlannedAt(t.Planned().OnDay(day.Time(), c.Words.Zone))
}

// choose has what set chooses stand for the words about m, which are taken out.
func (f *Field) choose(m quickadd.Meaning, r Reading, set func(*choices)) {
	written, at := f.Text(), 0
	var kept strings.Builder
	for _, s := range r.said[m] {
		kept.WriteString(written[at:s.From])
		at = s.To
	}
	kept.WriteString(written[at:])
	of := map[quickadd.Meaning]bool{m: true}
	maps.Copy(of, f.chosen.of)
	f.chosen.of = of
	set(&f.chosen)
	f.write(strings.Join(strings.Fields(kept.String()), " "))
}

// leave has the words be part of what the todo is called.
func (f *Field) leave(said []quickadd.Said) {
	written := f.Text()
	for _, s := range said {
		f.literal = append(f.literal, written[s.From:s.To])
	}
	f.write(written)
}

// write has text in the field, and the keyboard after it.
func (f *Field) write(text string) {
	if text == f.Text() {
		f.show(text)
	} else {
		f.SetText(text)
	}
	f.cfg.Focus(f.Entry)
}
