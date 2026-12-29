package client

import (
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	unreadIcon     = readIcon
	seenIcon       = symbolic.MailOpen
	todayIcon      = symbolic.Clock
	weekIcon       = symbolic.Calendar
	olderIcon      = symbolic.History
	filteringClass = "filtering"
)

type period uint8

const (
	anyTime period = iota
	today
	lastWeek
	older
)

var periodNames = [...]string{anyTime: "any", today: "today", lastWeek: "week", older: "older"}

func (p period) MarshalText() ([]byte, error) { return remember.Text(p, periodNames[:], "the period") }

func (p *period) UnmarshalText(text []byte) error {
	return remember.Parse(text, periodNames[:], "the period", p)
}

type readFilter mailapi.ReadState

var readNames = [...]string{mailapi.ReadAny: "any", mailapi.ReadUnread: "unread", mailapi.ReadSeen: "read"}

func (r readFilter) MarshalText() ([]byte, error) {
	return remember.Text(r, readNames[:], "the read state")
}

func (r *readFilter) UnmarshalText(text []byte) error {
	return remember.Parse(text, readNames[:], "the read state", r)
}

type listFilter struct {
	Read        readFilter `json:"read"`
	Flagged     bool       `json:"flagged"`
	Attachments bool       `json:"attachments"`
	Period      period     `json:"period"`
}

func (f listFilter) on() bool { return f != listFilter{} }

func (f listFilter) at(now time.Time) mailapi.Filter {
	out := mailapi.Filter{Read: mailapi.ReadState(f.Read), Flagged: f.Flagged, Attachments: f.Attachments}
	midnight, week := i18n.RecentDays(now)
	switch f.Period {
	case anyTime:
	case today:
		out.Since = midnight.Unix()
	case lastWeek:
		out.Since = week.Unix()
	case older:
		out.Before = week.Unix()
	}
	return out
}

type filterChoice struct {
	name, icon string
	holds      func(f listFilter) bool
	set        func(f listFilter, on bool) listFilter
}

func readChoice(name, icon string, state mailapi.ReadState) filterChoice {
	return filterChoice{
		name: name, icon: icon,
		holds: func(f listFilter) bool { return f.Read == readFilter(state) },
		set: func(f listFilter, on bool) listFilter {
			f.Read = readFilter(mailapi.ReadAny)
			if on {
				f.Read = readFilter(state)
			}
			return f
		},
	}
}

func periodChoice(name, icon string, p period) filterChoice {
	return filterChoice{
		name: name, icon: icon,
		holds: func(f listFilter) bool { return f.Period == p },
		set: func(f listFilter, on bool) listFilter {
			f.Period = anyTime
			if on {
				f.Period = p
			}
			return f
		},
	}
}

var filterGroups = [][]filterChoice{
	{readChoice("mail-filter-unread", unreadIcon, mailapi.ReadUnread), readChoice("mail-filter-read", seenIcon, mailapi.ReadSeen)},
	{
		{"mail-filter-flagged", flagIcon, func(f listFilter) bool { return f.Flagged }, func(f listFilter, on bool) listFilter { f.Flagged = on; return f }},
		{"mail-filter-attachments", attachIcon, func(f listFilter) bool { return f.Attachments }, func(f listFilter, on bool) listFilter { f.Attachments = on; return f }},
	},
	{periodChoice("mail-filter-today", todayIcon, today), periodChoice("mail-filter-week", weekIcon, lastWeek), periodChoice("mail-filter-older", olderIcon, older)},
}

var filterChoices = slices.Concat(filterGroups...)

type filterBar struct {
	root    *widget.Box
	toggles []*widget.ToggleButton
	clear   *widget.Button
	cur     listFilter
	changed func(f listFilter)
}

func newFilterBar(c *Client, cur listFilter, changed func(f listFilter)) *filterBar {
	cfg := c.cfg
	b := &filterBar{cur: cur, changed: changed, toggles: make([]*widget.ToggleButton, 0, len(filterChoices))}
	flow := widget.NewWrapBox(cfg.Space(tokens.SpaceSM), cfg.Space(tokens.Space2XS), widget.JustifyStart)
	b.root = widget.NewBox(widget.Column, 0, 0)
	b.root.AddClass("mail-filters")
	b.root.SetAccessibleName(locale.T().Get("mail-filters"))
	b.root.SetPadding(render.Insets{Left: cfg.Space(tokens.SpaceSM), Right: cfg.Space(tokens.SpaceSM), Bottom: cfg.Space(tokens.SpaceXS)})
	b.root.Append(flow, false)
	for _, g := range filterGroups {
		group := widget.NewBox(widget.Row, cfg.Space(tokens.Space2XS), 0)
		group.AddClass("mail-filter-group")
		for _, ch := range g {
			t := b.toggle(cfg, ch)
			b.toggles = append(b.toggles, t)
			group.AppendAligned(t, false, widget.AlignCenter)
		}
		flow.Append(group)
	}
	b.clear = c.actionButton(clearAction)
	flow.Append(b.clear)
	b.show()
	return b
}

func (b *filterBar) toggle(cfg Config, ch filterChoice) *widget.ToggleButton {
	t := widget.NewToggleButton(cfg.Icon(ch.icon), 0, 0)
	t.AddClass(css.Ghost, css.Icon, css.Small, "mail-filter")
	name := locale.T().Get(ch.name)
	t.SetTooltip(name)
	t.SetAccessibleName(name)
	t.SetActive(ch.holds(b.cur))
	t.OnToggled = func(on bool) {
		if on != ch.holds(b.cur) {
			b.set(ch.set(b.cur, on))
		}
	}
	return t
}

func (b *filterBar) set(f listFilter) {
	b.cur = f
	b.show()
	b.changed(f)
}

func (b *filterBar) show() {
	for i, ch := range filterChoices {
		b.toggles[i].SetActive(ch.holds(b.cur))
	}
	b.clear.SetVisible(b.cur.on())
	if b.cur.on() {
		b.root.AddClass(filteringClass)
	} else {
		b.root.RemoveClass(filteringClass)
	}
}
