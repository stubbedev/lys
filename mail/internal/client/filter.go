package client

import (
	"time"

	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

type period uint8

const (
	anyTime period = iota
	today
	lastWeek
	older
)

type listFilter struct {
	read        mailapi.ReadState
	flagged     bool
	attachments bool
	period      period
}

func (f listFilter) on() bool { return f != listFilter{} }

func (f listFilter) at(now time.Time) mailapi.Filter {
	out := mailapi.Filter{Read: f.read, Flagged: f.flagged, Attachments: f.attachments}
	d := daysOf(now)
	switch f.period {
	case anyTime:
	case today:
		out.Since = d.today.Unix()
	case lastWeek:
		out.Since = d.week.Unix()
	case older:
		out.Before = d.week.Unix()
	}
	return out
}

type filterChoice struct {
	name  string
	holds func(f listFilter) bool
	set   func(f listFilter, on bool) listFilter
}

func readChoice(name string, state mailapi.ReadState) filterChoice {
	return filterChoice{
		name:  name,
		holds: func(f listFilter) bool { return f.read == state },
		set: func(f listFilter, on bool) listFilter {
			f.read = mailapi.ReadAny
			if on {
				f.read = state
			}
			return f
		},
	}
}

func periodChoice(name string, p period) filterChoice {
	return filterChoice{
		name:  name,
		holds: func(f listFilter) bool { return f.period == p },
		set: func(f listFilter, on bool) listFilter {
			f.period = anyTime
			if on {
				f.period = p
			}
			return f
		},
	}
}

var filterChoices = []filterChoice{
	readChoice("mail-filter-unread", mailapi.ReadUnread),
	readChoice("mail-filter-read", mailapi.ReadSeen),
	{"mail-filter-flagged", func(f listFilter) bool { return f.flagged }, func(f listFilter, on bool) listFilter { f.flagged = on; return f }},
	{"mail-filter-attachments", func(f listFilter) bool { return f.attachments }, func(f listFilter, on bool) listFilter { f.attachments = on; return f }},
	periodChoice("mail-filter-today", today),
	periodChoice("mail-filter-week", lastWeek),
	periodChoice("mail-filter-older", older),
}

type filterBar struct {
	root    *widget.FlowBox
	toggle  *widget.ToggleButton
	choices []*widget.ToggleButton
	cur     listFilter
	changed func(f listFilter)
}

func newFilterBar(cfg Config, changed func(f listFilter)) *filterBar {
	b := &filterBar{changed: changed}
	t := locale.T()
	b.toggle = widget.NewToggleButton(widget.NewLabel(cfg.face(styling.Body), t.Get("mail-filters"), 0), 0, 0)
	b.toggle.AddClass("mail-filter-toggle", css.Flat)
	b.toggle.SetTooltip(filterAction.tooltip())
	b.toggle.SetAccessibleName(filterAction.title())
	b.toggle.OnToggled = b.shown
	b.root = widget.NewFlowBox(cfg.space(tokens.Space2XS), cfg.space(tokens.Space2XS))
	b.root.AddClass("mail-filters")
	b.root.SetAccessibleName(t.Get("mail-filters"))
	b.root.SetVisible(false)
	for _, c := range filterChoices {
		chip := widget.NewToggleButton(widget.NewLabel(cfg.face(styling.Caption), t.Get(c.name), 0), 0, 0)
		chip.AddClass("mail-filter", css.Small)
		chip.SetAccessibleName(t.Get(c.name))
		chip.OnToggled = func(on bool) {
			if on != c.holds(b.cur) {
				b.set(c.set(b.cur, on))
			}
		}
		b.choices = append(b.choices, chip)
		b.root.Append(chip)
	}
	return b
}

func (b *filterBar) set(f listFilter) {
	b.cur = f
	for i, c := range filterChoices {
		b.choices[i].SetActive(c.holds(f))
	}
	b.changed(f)
}

func (b *filterBar) shown(on bool) {
	b.root.SetVisible(on)
	if !on && b.cur.on() {
		b.set(listFilter{})
	}
}

func (b *filterBar) flip() (first widget.Widget, open bool) {
	b.toggle.SetActive(!b.toggle.Active())
	return b.choices[0], b.toggle.Active()
}
