package widget

import (
	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/widget/css"
)

// PreferencesGroup and PreferencesPage (#93): the labeled, bordered
// boxed-list a settings page is made of, and the scrolling page that
// stacks groups. Both are plain composites over Box and Scroll - the
// group paints the boxed-list look (surface card, rounded border, a
// hairline between rows) that a stylesheet can restyle through the
// `rows` element.

// PreferencesGroup is a labeled boxed list of rows: a header line
// (title plus an optional suffix, the adw description slot), the
// bordered card, and rows separated by hairlines. Add appends rows;
// any widget works, ActionRow and friends are the point.
type PreferencesGroup struct {
	composite
	head   *Box
	title  *Label
	suffix *Label
	rows   *Box
}

// The preferences metrics at scale 1: a group header's text sits
// prefsHeadStep under the rows' with prefsHeadGap between its parts and
// prefsGroupGap above the card, whose corners round by prefsRadius and
// whose hairlines keep prefsRuleInset from its sides; a page spaces its
// groups prefsPageGap apart inside prefsPagePad, at most prefsPageWidth
// wide.
const (
	prefsHeadStep  = 1
	prefsHeadGap   = 8
	prefsGroupGap  = 6
	prefsRadius    = 12
	prefsRuleInset = 8
	prefsPageGap   = 24
	prefsPagePad   = 12
	prefsPageWidth = 600
)

// NewPreferencesGroup returns an empty group; title empty skips the
// header line.
func NewPreferencesGroup(tf TextFace, title string) *PreferencesGroup {
	face, sizePx := tf.Font, tf.Px
	face = requireFace("widget.NewPreferencesGroup", face)
	th := lengths()
	g := &PreferencesGroup{}
	head := TextFace{Font: face, Px: sizePx - th.PxF(prefsHeadStep)}
	g.title = NewLabel(head, title, 0)
	g.title.AddClass(css.DimLabel)
	g.suffix = NewLabel(head, "", 0)
	g.suffix.AddClass(css.Accent)
	g.head = NewBox(Row, th.Px(prefsHeadGap), 0)
	g.head.Append(NewSpacer(0, 0), true)
	g.head.Append(g.suffix, false)
	g.head.InsertAt(0, g.title, false)
	g.rows = NewBox(Column, 0, 0)
	column := NewBox(Column, th.Px(prefsGroupGap), 0)
	if title != "" {
		column.Append(g.head, false)
	}
	column.Append(g.rows, false)
	g.initComposite(g, column)
	g.SetHExpand(true)
	g.surfaceRadius = th.Px(prefsRadius)
	return g
}

func (g *PreferencesGroup) elementName() (Widget, string) { return g, "rows" }

// SetTitle sets the header title.
func (g *PreferencesGroup) SetTitle(t string) { g.title.SetText(t) }

// SetSuffix sets the header's trailing note (the adw description
// slot); empty hides it.
func (g *PreferencesGroup) SetSuffix(s string) { g.suffix.SetText(s) }

// Add appends a row to the card.
func (g *PreferencesGroup) Add(w Widget) {
	g.rows.Append(w, false)
	g.InvalidateLayout()
}

// Paint draws the boxed-list card around the rows with hairlines
// between them.
func (g *PreferencesGroup) Paint(cv *render.Canvas) {
	th := Current()
	g.paintSurface(cv, g.rows.Bounds(), th.CardColor())
	PaintChild(cv, g.root)
	for i, row := range g.rows.Children() {
		if child, ok := row.(Boundser); ok && i > 0 {
			b := child.Bounds()
			in := th.Px(prefsRuleInset)
			cv.FillRect(render.Rect{X: g.rows.Bounds().X + in, Y: b.Y, W: g.rows.Bounds().W - 2*in, H: th.Px(sepThickness)}, th.Border)
		}
	}
}

// PreferencesPage is the scrolling stack of groups: a column of
// groups in a vertical Scroll, clamped to a readable width - the adw
// page.
type PreferencesPage struct {
	composite
	column *Box
	scroll *Scroll
	title  string
	icon   string
	reveal Widget
}

// SetTitle names the page for a PreferencesView's switcher and search.
func (p *PreferencesPage) SetTitle(t string) { p.title = t }

// Title returns the page name.
func (p *PreferencesPage) Title() string { return p.title }

// SetIconName sets the page's switcher icon by theme name.
func (p *PreferencesPage) SetIconName(name string) { p.icon = name }

// Reveal scrolls the page so w is in view at the next layout.
func (p *PreferencesPage) Reveal(w Widget) {
	p.reveal = w
	p.InvalidateLayout()
}

// Arrange lays the page out, then brings a pending Reveal into view.
func (p *PreferencesPage) Arrange(r render.Rect) {
	p.composite.Arrange(r)
	if w := p.reveal; w != nil {
		p.reveal = nil
		if b, ok := w.(interface{ Bounds() render.Rect }); ok {
			RevealRect(w, b.Bounds())
		}
	}
}

// NewPreferencesPage returns an empty page.
func NewPreferencesPage() *PreferencesPage {
	p := &PreferencesPage{}
	th := lengths()
	p.column = NewBox(Column, th.Px(prefsPageGap), th.Px(prefsPagePad))
	// The page scrolls vertically only, so the groups lay out at the
	// viewport's width, clamped readable (adw's clamp), and asks for
	// its groups' height, as adw's page does: a dialog sizes to it.
	p.scroll = NewScroll(NewClamp(th.Px(prefsPageWidth), p.column))
	p.scroll.VerticalOnly = true
	p.scroll.PropagateNaturalHeight = true
	p.initComposite(p, p.scroll)
	return p
}

// Add appends a group (or any widget) to the page.
func (p *PreferencesPage) Add(w Widget) {
	p.column.Append(w, false)
	p.InvalidateLayout()
}

// ScrollBy forwards wheel and gesture scrolling to the page's scroll.
func (p *PreferencesPage) ScrollBy(dx, dy int) { p.scroll.ScrollBy(dx, dy) }
