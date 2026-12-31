package client

import (
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/wording"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	yearLong = 12
	// monthsAcross is how many months of a year stand in a row at most.
	monthsAcross = 4
	// toldOfDay is how many events of a day its tooltip names.
	toldOfDay = 6
)

// year is twelve months, the days with something on them marked.
type year struct {
	c      *Client
	root   *widget.Scroll
	months [yearLong]*widget.Calendar
	// marked is the year the marks are of.
	marked int
	// telling is set while the months are told the day rather than tell it.
	telling bool
}

func newYear(c *Client) *year {
	y := &year{c: c}
	room := c.cfg.Space(tokens.SpaceXL)
	months := widget.NewFlowBox(room, room)
	months.SetSelectionMode(widget.SelectionNone)
	months.SetMaxChildrenPerLine(monthsAcross)
	for i := range y.months {
		m := widget.NewCalendar(c.cfg.Face(styling.Caption), c.today(), widget.Date{})
		m.SetNames(c.names)
		m.SetCompact(true)
		m.SetPinned(true)
		m.SetWeekNumbers(c.cfg.Options.WeekNumbers)
		m.OnSelect = y.chosen
		m.OnOpen = c.openDay
		m.OnLeave = func(day widget.Date) {
			c.goTo(day)
			c.focus(y.focus())
		}
		m.Detail = y.told
		y.months[i] = m
		months.Append(m)
	}
	body := widget.NewBox(widget.Column, 0, 0)
	body.AddClass("calendar-year")
	body.SetPadding(render.Insets{Left: room, Right: room, Top: room, Bottom: room})
	body.Append(months, false)
	y.root = widget.NewScroll(body)
	y.root.VerticalOnly, y.root.FillX, y.root.ShowBars, y.root.Overlay = true, true, true, true
	return y
}

// heed shows the months as o has it.
func (y *year) heed(o config.CalendarConfig) {
	for _, m := range y.months {
		m.SetWeekNumbers(o.WeekNumbers)
	}
}

func (y *year) chosen(day widget.Date) {
	if y.telling {
		return
	}
	y.c.arrive(day)
	y.show(day)
}

// told is what there is on day, a line each.
func (y *year) told(day widget.Date) string {
	var lines []string
	y.c.book.each(day, day, func(i *item) {
		if len(lines) < toldOfDay {
			lines = append(lines, title(i.event.Title))
		} else if len(lines) == toldOfDay {
			lines = append(lines, "…")
		}
	})
	return strings.Join(lines, "\n")
}

func (y *year) widget() widget.Widget { return y.root }

func (y *year) focus() widget.Widget { return y.months[y.c.day.Month-1] }

func (y *year) show(day widget.Date) {
	y.telling = true
	defer func() { y.telling = false }()
	for i, m := range y.months {
		first := widget.Date{Year: day.Year, Month: time.Month(i + 1), Day: 1}
		m.SetToday(y.c.today())
		m.ShowMonth(first)
		m.SetAccessibleName(y.c.names.month(first))
		at := widget.Date{}
		if first == day.FirstOfMonth() {
			at = day
		}
		if m.Selection() != at {
			m.Select(at)
		}
	}
	if y.marked != day.Year {
		y.refresh()
	}
}

func (y *year) turn(by int) widget.Date { return y.c.day.AddMonths(by * yearLong) }

func (y *year) title() string { return strconv.Itoa(y.c.day.Year) }

func (y *year) refresh() {
	y.marked = y.c.day.Year
	first := widget.Date{Year: y.marked, Month: time.January, Day: 1}
	last := first.AddMonths(yearLong).AddDays(-1)
	var marked [yearLong][]widget.Date
	for _, e := range y.c.book.Events(first, last) {
		from, to := wording.DaysOf(e.When)
		if from.Before(first) {
			from = first
		}
		for day := from; !to.Before(day) && !last.Before(day); day = day.AddDays(1) {
			marked[day.Month-1] = append(marked[day.Month-1], day)
		}
	}
	for i, m := range y.months {
		m.SetMarks(marked[i]...)
	}
}

func (y *year) bounds(widget.EventID) (render.Rect, bool) { return render.Rect{}, false }

func (y *year) draft(widget.EventDraft) (render.Rect, bool) { return render.Rect{}, false }
