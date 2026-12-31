package client

import (
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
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
	rows  *sideList
	lines *widgets.BoxRows[sideLine, sideKey]
	// telling is set while the month is told the day rather than tells it.
	telling bool
}

// sideList is the calendars and the lists of todos, with headings between them.
type sideList struct{ *widget.Box }

// Role implements widget.Roleer.
func (*sideList) Role() widget.Role { return widget.RoleList }

// lineKind is what a line of the sidebar is.
type lineKind uint8

const (
	// headingLine is over the rows of an account, and over the todos.
	headingLine lineKind = iota
	calendarLine
	todosLine
)

// sideKey is what a line is of, a heading the first row below it.
type sideKey struct {
	kind     lineKind
	calendar calendarapi.CalendarID
	todos    todoFilter
}

// sideLine is what a line shows, but for what its sideRow tells.
type sideLine struct {
	sideKey
	name     string
	icon     string
	color    render.Color
	state    calendarapi.State
	readOnly bool
}

// sideRow is one of a sideList, around the control it is.
type sideRow struct {
	*widget.Box
	position, of int
	// tell has the control show whether it is on.
	tell func()
}

func (r *sideRow) item() *sideRow { return r }

// Role implements widget.Roleer.
func (*sideRow) Role() widget.Role { return widget.RoleListItem }

// AccessibleItem implements widget.AccessibleItem.
func (r *sideRow) AccessibleItem() (position, of int) { return r.position, r.of }

func newSideRow(control widget.Widget) *sideRow {
	return &sideRow{Box: widget.NewBox(widget.Column, 0, 0).Append(control, false)}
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
	s.rows = &sideList{widget.NewBox(widget.Column, 0, 0)}
	s.lines = widgets.NewBoxRows(s.rows.Box, func(l sideLine) sideKey { return l.sideKey }, s.line)
	s.rows.AddClass("calendar-lists")
	s.rows.SetAccessibleName(locale.T().Get("calendar-calendars"))
	pad := cfg.Space(tokens.SpaceSM)
	s.rows.SetPadding(render.Insets{Left: pad, Right: pad, Bottom: pad})
	scroll := widget.NewScroll(s.rows)
	scroll.VerticalOnly, scroll.FillX, scroll.FillY, scroll.ShowBars, scroll.Overlay = true, true, true, true, true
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

// listed are the calendars by their accounts, and then the todos.
func (s *sidebar) listed() []sideLine {
	var out []sideLine
	heading := func(name string, over sideKey) {
		over.kind = headingLine
		out = append(out, sideLine{sideKey: over, name: name})
	}
	head := ""
	for _, k := range s.c.calendars {
		if !k.Holds.Events {
			continue
		}
		key := sideKey{kind: calendarLine, calendar: k.ID}
		if of := s.accountOf(k); of != head {
			head = of
			heading(of, key)
		}
		out = append(out, sideLine{sideKey: key, name: k.Look.Name, color: s.c.book.color(k.Look.Color), state: k.State, readOnly: k.ReadOnly})
	}
	heading(locale.T().Get("calendar-view-todos"), sideKey{todos: todoFilter{scope: todosToday}})
	for scope := todosToday; scope <= todosAll; scope++ {
		key := sideKey{kind: todosLine, todos: todoFilter{scope: scope}}
		out = append(out, sideLine{sideKey: key, name: locale.T().Get(todoScopeNames[scope]), icon: scopeIcons[scope]})
	}
	for _, k := range s.c.calendars {
		if k.Holds.Todos {
			key := sideKey{kind: todosLine, todos: todoFilter{scope: todosOf, list: k.ID}}
			out = append(out, sideLine{sideKey: key, name: k.Look.Name, icon: symbolic.List, color: s.c.book.color(k.Look.Color), readOnly: k.ReadOnly})
		}
	}
	return out
}

// line is l as a widget, which takes what is dropped on it unless it is only
// read.
func (s *sidebar) line(l sideLine) widget.Widget {
	switch l.kind {
	case calendarLine:
		row := s.calendar(l)
		if l.readOnly {
			return row
		}
		return &calendarDrop{row, s.c, l.calendar}
	case todosLine:
		row := s.opener(l)
		if l.readOnly {
			return row
		}
		return &todoDrop{row, s.c, l.todos.list}
	default:
		return s.heading(l.name)
	}
}

// refresh shows the calendars and the todos there are now.
func (s *sidebar) refresh() {
	s.lines.Become(s.listed())
	rows := s.items()
	for i, row := range rows {
		row.position, row.of = i+1, len(rows)
	}
	s.mark()
}

// items are the rows between the headings.
func (s *sidebar) items() []*sideRow {
	var out []*sideRow
	for _, w := range s.rows.Children() {
		if row, ok := w.(interface{ item() *sideRow }); ok {
			out = append(out, row.item())
		}
	}
	return out
}

var scopeIcons = map[todoScope]string{todosToday: symbolic.CalendarClock, todosUpcoming: symbolic.Calendar, todosAll: symbolic.Layers}

func (s *sidebar) name(text string) *widget.Label {
	l := widget.NewLabel(s.c.cfg.Face(styling.Body), text, 0)
	l.SetEllipsize(widget.EllipsizeEnd)
	return l
}

// opener opens todos and is marked while they are on show: unlike the calendars,
// a list of todos is not checked but gone to.
func (s *sidebar) opener(l sideLine) *sideRow {
	icon := s.c.cfg.Icon(l.icon)
	if l.color != 0 {
		icon.SetTint(l.color)
	}
	line := widget.NewBox(widget.Row, s.c.cfg.Space(tokens.SpaceSM), 0)
	line.AppendAligned(icon, false, widget.AlignCenter)
	line.AppendAligned(s.name(l.name), true, widget.AlignCenter)
	b := widget.NewButton(line, 0, 0)
	b.AddClass(css.Ghost, "calendar-scope")
	b.SetAccessibleName(l.name)
	b.OnClick = func() {
		s.c.showTodos(l.todos)
		s.c.panes.close()
	}
	row := newSideRow(b)
	row.tell = func() {
		v := s.c.views
		on := v.kind == todosView && v.todos.filter == l.todos
		row.SetState(widget.StateSelected, on)
		b.SetState(widget.StateSelected, on)
	}
	return row
}

// mark shows which calendars are shown, and which of the todos the view has.
func (s *sidebar) mark() {
	for _, row := range s.items() {
		row.tell()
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

func (s *sidebar) calendar(l sideLine) *sideRow {
	cfg := s.c.cfg
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	line.AppendAligned(s.name(l.name), true, widget.AlignCenter)
	said := l.name
	if mark, ok := stateMarks[l.state]; ok {
		text := locale.T().Get(mark.message)
		icon := cfg.Icon(mark.icon)
		icon.AddClass("calendar-state", string(l.state))
		icon.SetTooltip(text)
		line.AppendAligned(icon, false, widget.AlignCenter)
		said += ", " + text
	}
	check := widget.NewCheckButton(false)
	check.AddClass("calendar-row")
	check.SetColor(l.color)
	check.SetChild(line)
	check.SetAccessibleName(said)
	row := newSideRow(check)
	row.tell = func() {
		k, _ := s.c.calendar(l.calendar)
		check.OnChanged = nil
		check.SetChecked(k.Look.Shown)
		check.OnChanged = func(on bool) {
			s.c.look(l.calendar, func(l *calendarapi.Look) { l.Shown = on })
		}
	}
	return row
}

// waiting is how many changes were not sent yet, and whether any calendar
// cannot be reached.
func (s *sidebar) waiting() (changes int32, offline bool) {
	for _, k := range s.c.calendars {
		changes += k.Waiting
	}
	return changes, slices.ContainsFunc(s.c.calendars, func(k calendarapi.Calendar) bool { return k.State == calendarapi.Offline })
}
