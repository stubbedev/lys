package client

import (
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

type stateMark struct{ message, icon string }

var stateMarks = map[calendarapi.State]stateMark{
	calendarapi.Offline: {"calendar-state-offline", symbolic.CloudOff},
	calendarapi.Syncing: {"calendar-state-syncing", symbolic.LoaderCircle},
	calendarapi.SignIn:  {"calendar-state-sign-in", symbolic.KeyRound},
}

// kindMessages head the calendars that are of no account.
var kindMessages = map[calendarapi.Kind]string{
	calendarapi.Local:        "calendar-kind-local",
	calendarapi.Folder:       "calendar-kind-folder",
	calendarapi.Subscription: "calendar-kind-subscription",
	calendarapi.Contacts:     "calendar-kind-contacts",
	calendarapi.Online:       "calendar-kind-online",
}

// sidebar has a month to move by, and the calendars to show or hide.
type sidebar struct {
	c     *Client
	root  *widget.Box
	month *widget.Calendar
	rows  *widget.Box
	// scopes are the rows that open the todos, by what they show of them.
	scopes map[todoFilter]*widget.Button
	// telling is set while the month is told the day rather than tells it.
	telling bool
}

func newSidebar(c *Client) *sidebar {
	cfg := c.cfg
	s := &sidebar{c: c}
	s.month = c.newCalendar(c.day, func(day widget.Date) {
		if !s.telling {
			c.goTo(day)
			c.panes.close()
		}
	})
	s.month.SetCompact(true)
	s.rows = widget.NewBox(widget.Column, 0, 0)
	s.rows.AddClass("calendar-lists")
	s.rows.SetAccessibleName(locale.T().Get("calendar-calendars"))
	pad := cfg.Space(tokens.SpaceSM)
	s.rows.SetPadding(render.Insets{Left: pad, Right: pad, Bottom: pad})
	scroll := widget.NewScroll(s.rows)
	scroll.VerticalOnly, scroll.FillX, scroll.ShowBars, scroll.Overlay = true, true, true, true
	month := widget.NewBox(widget.Column, 0, pad)
	month.AddClass("calendar-month")
	month.AppendAligned(&dayDrop{Box: widget.NewBox(widget.Column, 0, 0).Append(s.month, false), side: s}, false, widget.AlignCenter)
	s.root = widget.NewBox(widget.Column, 0, 0)
	s.root.AddClass("calendar-sidebar")
	s.root.SetSizeRequest(cfg.Px(leastSidebarW), 0)
	s.root.Append(month, false)
	s.root.Append(scroll, true)
	return s
}

// showDay has the month show day.
func (s *sidebar) showDay(day widget.Date) {
	s.telling = true
	defer func() { s.telling = false }()
	s.month.SetToday(s.c.today())
	if s.month.Selection() != day {
		s.month.Select(day)
	}
}

func (s *sidebar) heading(text string) *widget.Label {
	l := widget.NewLabel(s.c.cfg.Face(styling.Caption), text, 0)
	l.AddClass(css.CaptionHeading, css.DimLabel, "calendar-account")
	l.SetEllipsize(widget.EllipsizeEnd)
	return l
}

// accountOf is what the calendars a calendar is listed with go by.
func (s *sidebar) accountOf(k calendarapi.Calendar) string {
	if k.Account == "" {
		return locale.T().Get(kindMessages[k.Kind])
	}
	for _, a := range s.c.accounts {
		if string(a.ID) != k.Account {
			continue
		}
		if a.Name != "" {
			return a.Name
		}
		return a.Identity.Address
	}
	return k.Account
}

func (s *sidebar) refresh() {
	s.rows.Clear()
	head := ""
	for _, k := range s.c.calendars {
		if !k.Holds.Events {
			continue
		}
		if of := s.accountOf(k); of != head {
			head = of
			s.rows.Append(s.heading(of), false)
		}
		var row widget.Widget = s.calendar(k)
		if !k.ReadOnly {
			drop := &calendarDrop{widget.NewBox(widget.Column, 0, 0).Append(row, false), s.c, k.ID}
			drop.SetAccessibleName(k.Look.Name)
			row = drop
		}
		s.rows.Append(row, false)
	}
	s.scopes = map[todoFilter]*widget.Button{}
	t := locale.T()
	s.rows.Append(s.heading(t.Get("calendar-view-todos")), false)
	for scope := todosToday; scope <= todosAll; scope++ {
		s.rows.Append(s.dropped(s.scope(scope), locale.T().Get(todoScopeNames[scope]), ""), false)
	}
	for _, k := range s.c.calendars {
		if k.Holds.Todos {
			var row widget.Widget = s.list(k)
			if !k.ReadOnly {
				row = s.dropped(row, k.Look.Name, k.ID)
			}
			s.rows.Append(row, false)
		}
	}
	s.mark()
}

// dropped is the row called name with what begins a todo dropped on it, in the
// list into.
func (s *sidebar) dropped(row widget.Widget, name string, into calendarapi.CalendarID) *todoDrop {
	drop := &todoDrop{widget.NewBox(widget.Column, 0, 0).Append(row, false), s.c, into}
	drop.SetAccessibleName(name)
	return drop
}

var scopeIcons = map[todoScope]string{todosToday: symbolic.CalendarClock, todosUpcoming: symbolic.Calendar, todosAll: symbolic.Layers}

func (s *sidebar) name(text string) *widget.Label {
	l := widget.NewLabel(s.c.cfg.Face(styling.Body), text, 0)
	l.SetEllipsize(widget.EllipsizeEnd)
	return l
}

// opener is a row that opens the todos of f, marked while they are on show.
func (s *sidebar) opener(f todoFilter, name string, icon *widget.Icon) *widget.Button {
	line := widget.NewBox(widget.Row, s.c.cfg.Space(tokens.SpaceSM), 0)
	line.AppendAligned(icon, false, widget.AlignCenter)
	line.AppendAligned(s.name(name), true, widget.AlignCenter)
	b := widget.NewButton(line, 0, 0)
	b.AddClass(css.Ghost, "calendar-scope")
	b.SetAccessibleName(name)
	b.OnClick = func() {
		s.c.showTodos(f)
		s.c.panes.close()
	}
	s.scopes[f] = b
	return b
}

func (s *sidebar) scope(scope todoScope) *widget.Button {
	return s.opener(todoFilter{scope: scope}, locale.T().Get(todoScopeNames[scope]), s.c.cfg.Icon(scopeIcons[scope]))
}

// list is a list of todos, by a list in its colour: unlike the calendars above
// it is not checked but gone to.
func (s *sidebar) list(k calendarapi.Calendar) *widget.Button {
	icon := s.c.cfg.Icon(symbolic.List)
	icon.SetTint(s.c.book.color(k.Look.Color))
	return s.opener(todoFilter{scope: todosOf, list: k.ID}, k.Look.Name, icon)
}

// mark shows which of the todos the view has.
func (s *sidebar) mark() {
	v := s.c.views
	for f, b := range s.scopes {
		b.SetClass("selected", v.kind == todosView && v.todos.filter == f)
	}
}

// dayDrop is the month with todos dropped on its days, which plans them.
type dayDrop struct {
	*widget.Box
	side *sidebar
}

// DragEnter implements widget.DragEnterer.
func (d *dayDrop) DragEnter(mimes []string, _ widget.Point) string {
	if d.side.c.dragged == nil || !slices.Contains(mimes, todoMime) {
		return ""
	}
	return todoMime
}

// Drop implements widget.Dropper.
func (d *dayDrop) Drop(_ string, _ []byte, p widget.Point) {
	if day, ok := d.side.month.DayAt(p); ok && d.side.c.dragged != nil {
		d.side.c.planTodo(*d.side.c.dragged, day)
	}
}

func (s *sidebar) calendar(k calendarapi.Calendar) *widget.CheckButton {
	cfg := s.c.cfg
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	line.AppendAligned(s.name(k.Look.Name), true, widget.AlignCenter)
	said := k.Look.Name
	if mark, ok := stateMarks[k.State]; ok {
		text := locale.T().Get(mark.message)
		icon := cfg.Icon(mark.icon)
		icon.AddClass("calendar-state", string(k.State))
		icon.SetTooltip(text)
		line.AppendAligned(icon, false, widget.AlignCenter)
		said += ", " + text
	}
	check := widget.NewCheckButton(k.Look.Shown)
	check.AddClass("calendar-row")
	check.SetColor(s.c.book.color(k.Look.Color))
	check.SetChild(line)
	check.SetAccessibleName(said)
	check.OnChanged = func(on bool) {
		s.c.look(k.ID, func(l *calendarapi.Look) { l.Shown = on })
	}
	return check
}

// waiting is how many changes were not sent yet, and whether any calendar
// cannot be reached.
func (s *sidebar) waiting() (changes int32, offline bool) {
	for _, k := range s.c.calendars {
		changes += k.Waiting
	}
	return changes, slices.ContainsFunc(s.c.calendars, func(k calendarapi.Calendar) bool { return k.State == calendarapi.Offline })
}
