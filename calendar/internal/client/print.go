package client

import (
	"errors"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/glibclocale"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	// marginMM is what is left free around a printed page.
	marginMM = 12
	// printFrom and printTo are the hours a printed day has at least.
	printFrom, printTo = 7, 19
)

// letterMM is the paper of the locales that have not A4, as glibc rounds it.
var letterMM = [2]uint32{216, 279}

// PaperOf is the paper that a locale prints on.
func PaperOf(p glibclocale.Paper) app.Paper {
	if w, h := p.Millimetres(); [2]uint32{w, h} == letterMM {
		return app.PaperLetter
	}
	return app.PaperA4
}

// page is a view on paper: its title over a grid of its days, with the events
// that were on them as it was asked for.
type page struct {
	title       string
	orientation app.PageOrientation
	events      []widget.Event
	body        func(tf widget.TextFace, src widget.EventSource) widget.Widget
}

// Events implements widget.EventModel.
func (p page) Events(first, last widget.Date) []widget.Event {
	return slices.DeleteFunc(slices.Clone(p.events), func(e widget.Event) bool {
		from, to := daysOf(e.When)
		return last.Before(from) || to.Before(first)
	})
}

// print prints the days on show, or their month where they are no grid of
// days.
func (c *Client) print() {
	p := c.monthPage()
	if h, ok := c.views.shown.(*hours); ok {
		p = h.page()
	}
	m := app.PageMargins{Top: marginMM, Bottom: marginMM, Left: marginMM, Right: marginMM}
	c.cfg.Host.Print(app.PrintJob{
		Title: p.title,
		Setup: app.PageSetup{Paper: c.cfg.Paper, Orientation: p.orientation, Margins: m},
		Pages: func(app.PageLayout) int { return 1 },
		Paint: func(cv *render.Canvas, _ int, l app.PageLayout) { c.paint(cv, p, l.Printable) },
	}, func(err error) {
		if err != nil && !errors.Is(err, app.ErrPortalDenied) {
			c.failed(locale.T().Get("calendar-print-failed"), err, c.print)
		}
	})
}

func (c *Client) paint(cv *render.Canvas, p page, at render.Rect) {
	metrics := widgets.Metrics{Font: c.cfg.Font, Scale: 1}
	c.cfg.OnPaper(func(sheet *widget.Stylesheet) {
		name := widget.NewLabel(metrics.Face(styling.Title), p.title, 0)
		name.AddClass("calendar-title")
		root := widget.NewBox(widget.Column, metrics.Space(tokens.SpaceMD), 0)
		root.AddClass("calendar-page")
		root.AttachStylesheet(sheet)
		root.Append(name, false)
		root.Append(p.body(metrics.Face(styling.Body), widget.EventSource{Model: p, Zone: c.cfg.Zone, Now: func() time.Time { return time.Time{} }}), true)
		widget.SizeWithin(root, widget.Size{W: at.W, H: at.H})
		widget.ArrangeOwn(root, at)
		widget.PaintChild(cv, root)
	})
}

func (c *Client) monthPage() page {
	first := c.day.FirstOfMonth()
	return page{
		title: c.names.month(c.day), orientation: app.Landscape,
		events: c.book.Events(first.AddDays(-weekLong), first.AddMonths(1).AddDays(weekLong)),
		body: func(tf widget.TextFace, src widget.EventSource) widget.Widget {
			g := widget.NewMonthGrid(tf, src, first)
			g.SetNames(c.names)
			g.SetTitled(false)
			return g
		},
	}
}

func (h *hours) page() page {
	first, days, _ := h.span(h.c.day)
	events := h.c.book.Events(first, first.AddDays(days-1))
	from, to := printFrom, printTo
	for _, e := range events {
		w, timed := e.When.(widget.EventTimes)
		if !timed {
			continue
		}
		from = min(from, w.Start.Hour())
		to = max(to, w.End.Add(time.Hour-time.Nanosecond).Hour())
		if widget.DateOf(w.Start).Before(widget.DateOf(w.End)) {
			from, to = 0, 24
		}
	}
	p := page{
		title: h.c.names.longSpan(first, first.AddDays(days-1)), events: events,
		body: func(tf widget.TextFace, src widget.EventSource) widget.Widget {
			g := widget.NewTimeGrid(tf, src, first, days)
			g.SetNames(h.c.names)
			g.SetLaneOpen(true)
			g.ShowHours(from, to)
			return g
		},
	}
	if days > 1 {
		p.orientation = app.Landscape
	}
	return p
}
