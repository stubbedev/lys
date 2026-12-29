package client

import (
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/remember"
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

// filterChoice is something the list can be narrowed to, or for the first of a
// kind, not narrowed.
type filterChoice struct {
	name  string
	holds func(f listFilter) bool
	pick  func(f listFilter) listFilter
}

func readChoice(name string, state mailapi.ReadState) filterChoice {
	return filterChoice{
		name:  name,
		holds: func(f listFilter) bool { return f.Read == readFilter(state) },
		pick:  func(f listFilter) listFilter { f.Read = readFilter(state); return f },
	}
}

func periodChoice(name string, p period) filterChoice {
	return filterChoice{
		name:  name,
		holds: func(f listFilter) bool { return f.Period == p },
		pick:  func(f listFilter) listFilter { f.Period = p; return f },
	}
}

// filterGroup are choices of one kind: one of them holds, or each by itself.
type filterGroup struct {
	name    string
	kind    widget.ItemKind
	choices []filterChoice
}

var filterGroups = []filterGroup{
	{"read", widget.ItemRadio, []filterChoice{
		readChoice("mail-filter-all", mailapi.ReadAny), readChoice("mail-filter-unread", mailapi.ReadUnread), readChoice("mail-filter-read", mailapi.ReadSeen),
	}},
	{"with", widget.ItemCheck, []filterChoice{
		{"mail-filter-flagged", func(f listFilter) bool { return f.Flagged }, func(f listFilter) listFilter { f.Flagged = !f.Flagged; return f }},
		{"mail-filter-attachments", func(f listFilter) bool { return f.Attachments }, func(f listFilter) listFilter { f.Attachments = !f.Attachments; return f }},
	}},
	{"period", widget.ItemRadio, []filterChoice{
		periodChoice("mail-filter-any-time", anyTime), periodChoice("mail-filter-today", today), periodChoice("mail-filter-week", lastWeek), periodChoice("mail-filter-older", older),
	}},
}

// words are what f narrows the list to, none for nothing.
func (f listFilter) words() []string {
	var out []string
	for _, g := range filterGroups {
		for _, ch := range g.choices {
			if ch.holds(f) && !ch.holds(listFilter{}) {
				out = append(out, locale.T().Get(ch.name))
			}
		}
	}
	return out
}

// narrowing is what the list shows and how, and the menu that changes it.
type narrowing struct {
	m      *messageList
	cur    listFilter
	button *widget.Button
	// line says what is on where that is not the usual, and clear ends it.
	line  *widget.Box
	says  *widget.Label
	clear *widget.Button
}

func newNarrowing(m *messageList, cur listFilter) *narrowing {
	cfg, t := m.c.cfg, locale.T()
	n := &narrowing{m: m, cur: cur}
	content := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	content.AppendAligned(widget.NewLabel(cfg.Face(styling.Body), t.Get("mail-filter"), 0), false, widget.AlignCenter)
	content.AppendAligned(cfg.Icon(symbolic.ChevronDown), false, widget.AlignCenter)
	n.button = quietButton(content, filterAction.Tooltip(t), n.open)
	n.button.AddClass("mail-filter")
	n.says = widget.NewLabel(cfg.Face(styling.Caption), "", 0)
	n.says.AddClass(css.Caption, "mail-filter-words")
	n.says.SetEllipsize(widget.EllipsizeEnd)
	n.clear = quietButton(widget.NewLabel(cfg.Face(styling.Caption), clearAction.Title(t), 0), clearAction.Tooltip(t), func() { n.set(listFilter{}) })
	n.line = m.c.strip("mail-filter-line", n.says, n.clear)
	return n
}

// menu has every choice, those that hold checked.
func (n *narrowing) menu() []widget.MenuItem {
	t := locale.T()
	var items []widget.MenuItem
	for _, g := range filterGroups {
		for _, ch := range g.choices {
			items = append(items, widget.MenuItem{Label: t.Get(ch.name), Kind: g.kind, Group: g.name, Checked: ch.holds(n.cur), OnClick: func() { n.set(ch.pick(n.cur)) }})
		}
		items = append(items, widget.MenuSeparator())
	}
	return append(items,
		widget.MenuItem{Label: t.Get("mail-view-threaded"), Kind: widget.ItemCheck, Checked: n.m.view == Threaded, Accel: viewKeys[0].Label(), OnClick: n.m.flip},
		widget.MenuSeparator(),
		widget.MenuItem{Label: clearAction.Title(t), Disabled: !n.cur.on(), OnClick: func() { n.set(listFilter{}) }},
	)
}

func (n *narrowing) open() { n.m.c.openMenu(n.button, n.menu()) }

func (n *narrowing) set(f listFilter) {
	if f == n.cur {
		return
	}
	n.cur = f
	n.m.c.remembered.Change(func(r *Remembered) { r.Filter = f })
	n.tell()
	n.m.reload()
}

// tell says in words what is on.
func (n *narrowing) tell() {
	words := n.cur.words()
	if n.m.view == Flat {
		words = append(words, locale.T().Get("mail-view-flat-on"))
	}
	n.says.SetText(strings.Join(words, " · "))
	n.line.SetVisible(len(words) > 0)
	n.clear.SetVisible(n.cur.on())
	n.button.SetState(widget.StateChecked, n.cur.on())
}
