package todofield

import (
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// labelIconPx is the size of the icon of a label at scale 1.
	labelIconPx = 13
	// longLabel is how many characters a label has room for.
	longLabel = 24
)

// Remark is one thing said of a todo: an icon and a text, in a tone, which is a
// class, and what both are in words.
type Remark struct {
	Icon, Text, Name, Tone string
	// Tint is the color of the icon, 0 for that of the text.
	Tint render.Color
	// Drops is whether a click takes away what it says, which a cross shows.
	Drops bool
}

// Bare is the remark as an icon alone.
func (m Remark) Bare() Remark {
	m.Text = ""
	return m
}

func quiet(icon, said string) Remark {
	return Remark{Icon: icon, Text: said, Name: said, Tone: css.DimLabel}
}

func PlaceRemark(at string) Remark { return quiet(symbolic.MapPin, at) }

func TagRemark(tag string) Remark { return quiet(symbolic.Tag, tag) }

func LevelRemark(l Level) Remark {
	m := quiet(symbolic.Flag, l.Said())
	m.Tone = l.Tone()
	return m
}

// ListRemark is the list called name, in its color.
func ListRemark(name string, color render.Color) Remark {
	m := quiet(symbolic.List, name)
	m.Tint = color
	return m
}

func (c Config) RuleRemark(rule string) Remark { return quiet(symbolic.Repeat, c.Words.Rule(rule)) }

func (c Config) DayRemark(at calendarapi.Moment) Remark {
	m := quiet(symbolic.Calendar, c.Words.Moment(at))
	if widget.DateOf(at.In(c.Words.Zone)) == c.Words.Today() {
		m.Tone = css.Accent
	}
	return m
}

// NewLabel is m as a button that does do.
func NewLabel(cfg widgets.Metrics, m Remark, do func(at *widget.Button)) *widget.Button {
	px := cfg.Px(labelIconPx)
	icon := widget.NewThemeIcon(m.Icon, px)
	if m.Tint != 0 {
		icon.SetTint(m.Tint)
	}
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	line.AppendAligned(icon, false, widget.AlignCenter)
	if m.Text != "" {
		says := widget.NewLabel(cfg.Face(styling.Caption), m.Text, 0)
		says.AddClass(css.Caption, css.Numeric)
		says.SetEllipsize(widget.EllipsizeEnd)
		says.SetMaxWidthChars(longLabel)
		line.AppendAligned(says, false, widget.AlignCenter)
	}
	if m.Drops {
		line.AppendAligned(widget.NewThemeIcon(symbolic.Close, px), false, widget.AlignCenter)
	}
	b := widget.NewButton(line, 0, 0)
	b.AddClass("calendar-label", m.Tone)
	b.SetTooltip(m.Name)
	b.SetAccessibleName(m.Name)
	b.SetFocusOnClick(false)
	b.OnClick = func() { do(b) }
	return b
}

// Remarks are the labels of remarks, each of which does something at a click. One
// that says what it did stays as another is said.
type Remarks struct {
	*widget.FlowBox
	cfg  widgets.Metrics
	do   func(i int, at *widget.Button)
	says []Remark
}

// NewRemarks says nothing yet; do hears of a click on the label of remark i.
func NewRemarks(cfg widgets.Metrics, do func(i int, at *widget.Button)) *Remarks {
	r := &Remarks{FlowBox: NewLabels(cfg), cfg: cfg, do: do}
	r.SetVisible(false)
	return r
}

// Say has the labels say now, and reports whether that is anything else.
func (r *Remarks) Say(now []Remark) bool {
	if slices.Equal(now, r.says) {
		return false
	}
	for i, m := range now {
		if i < len(r.says) {
			if r.says[i] == m {
				continue
			}
			r.RemoveAt(i)
		}
		r.Insert(i, NewLabel(r.cfg, m, func(at *widget.Button) { r.do(i, at) }))
	}
	for r.Len() > len(now) {
		r.RemoveAt(r.Len() - 1)
	}
	r.says = now
	r.SetVisible(len(now) > 0)
	return true
}

// NewLabels is a box for labels, which go on below where the line ends.
func NewLabels(cfg widgets.Metrics) *widget.FlowBox {
	gap := cfg.Space(tokens.SpaceXS)
	return widget.NewWrapBox(gap, gap, widget.JustifyStart)
}
