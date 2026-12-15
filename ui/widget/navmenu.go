package widget

import (
	"time"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget/css"
)

// NavigationMenuItem is one entry of a NavigationMenu: a trigger
// opening Content, or - without Content - a link running OnActivate.
type NavigationMenuItem struct {
	Label      string
	Content    Widget
	OnActivate func()
}

// NavigationLink is one link of a navigation panel's grid.
type NavigationLink struct {
	Title, Description string
	OnActivate         func()
}

// The navigation menu's delays: Radix's open delay, and the close
// grace that lets the pointer cross from a trigger to the panel.
const (
	navMenuOpenDelay  = 200 * time.Millisecond
	navMenuCloseDelay = 300 * time.Millisecond
)

// navLinkWidth is a panel link's width; its description wraps in it,
// at scale 1.
const navLinkWidth = 240

// navMenuIndicator is the caret's half width under the open trigger,
// navMenuTextPx a trigger's and a link's text size, navMenuGap the gap
// between a trigger's parts and a link's lines and navLinksGap the gap
// between links, at scale 1.
const (
	navMenuIndicator = 6
	navMenuTextPx    = 14
	navMenuGap       = 4
	navLinksGap      = 8
)

// NavigationMenu is a site's top navigation: a row of triggers whose
// panels open in one shared viewport under the menu, so moving between
// triggers swaps the panel in place and the viewport resizes to it,
// while a caret under the open trigger slides along. Resting the
// pointer on a trigger opens its panel, and it stays open while the
// pointer is on the menu or the panel; Enter, Space or Down on a
// focused trigger opens it with the keyboard in the panel, Left and
// Right step between the triggers, and Escape closes. It styles as the
// `navigationmenu` element: button.trigger rows (:checked while open),
// the .viewport panel box, and the panels' button.link entries.
type NavigationMenu struct {
	composite
	face     render.Font
	row      *Box
	items    []NavigationMenuItem
	triggers []*Button
	chevrons []*Box
	viewport *navMenuViewport

	active int
	// pointer and inViewport report the pointer on the menu and on the
	// open panel.
	pointer, inViewport bool
	pending             int
	timer               anim.Timer
	close               func()

	caret *anim.Spring
	at    [2]float64 // the caret's center x and whether it shows (0/1)
}

// navMenuViewport is the shared panel box: it tells the menu while the
// pointer is on it.
type navMenuViewport struct {
	*Box
	m *NavigationMenu
}

// hoverWithin keeps the panel open while the pointer is on it.
func (v *navMenuViewport) hoverWithin(on bool) {
	v.m.inViewport = on
	v.m.settle()
}

// NewNavigationMenu returns a menu of items.
func NewNavigationMenu(face render.Font, items ...NavigationMenuItem) *NavigationMenu {
	th := lengths()
	m := &NavigationMenu{face: requireFace("widget.NewNavigationMenu", face), row: NewBox(Row, th.Px(navMenuGap), 0), items: items, active: -1, pending: -1}
	m.viewport = &navMenuViewport{Box: NewBox(Column, 0, 0), m: m}
	m.viewport.AddClass("viewport")
	for i, it := range items {
		line := NewBox(Row, th.Px(navMenuGap), 0)
		line.AppendAligned(NewLabel(TextFace{Font: m.face, Px: th.PxF(navMenuTextPx)}, it.Label, 0), false, AlignCenter)
		chevron := NewBox(Column, 0, 0)
		if it.Content != nil {
			chevron.AddClass("chevron")
			chevron.Append(NewSymbol(SymbolChevronDown, th.Px(12)), true)
			line.AppendAligned(chevron, false, AlignCenter)
		}
		b := NewButton(line, 0, 0)
		b.AddClass("trigger")
		b.OnClick = func() { m.click(i) }
		b.SetOnHoverWithin(func(on bool) {
			if on {
				m.hoverTrigger(i)
			}
		})
		m.triggers = append(m.triggers, b)
		m.chevrons = append(m.chevrons, chevron)
		m.row.AppendAligned(b, false, AlignCenter)
	}
	m.caret = anim.NewSpring(m, anim.SpringSnappy, m.at[:], func(pos []float64) {
		copy(m.at[:], pos)
		m.Invalidate()
	})
	m.initComposite(m, m.row)
	m.boxed = true
	m.timer.Bind(m, m.due)
	return m
}

func (m *NavigationMenu) elementName() (Widget, string) { return m, "navigationmenu" }

// Active is the open panel's item, -1 for none.
func (m *NavigationMenu) Active() int { return m.active }

// click opens a trigger's panel or runs a link.
func (m *NavigationMenu) click(i int) {
	if m.items[i].Content == nil {
		m.dismiss()
		if run := m.items[i].OnActivate; run != nil {
			run()
		}
		return
	}
	if m.active == i {
		m.dismiss()
		return
	}
	m.show(i, false)
}

// hoverWithin tracks the pointer on the menu.
func (m *NavigationMenu) hoverWithin(on bool) {
	m.pointer = on
	m.settle()
}

// hoverTrigger makes the trigger under the pointer the one to open:
// at once while a panel is open, after the open delay otherwise.
func (m *NavigationMenu) hoverTrigger(i int) {
	if m.items[i].Content == nil {
		return
	}
	if m.active >= 0 {
		m.show(i, false)
		return
	}
	m.pending = i
	m.settle()
}

// settle schedules the panel toward what the pointer asks: the
// pending trigger's open after the open delay, closed after the close
// grace once the pointer left the menu and the panel.
func (m *NavigationMenu) settle() {
	switch m.wants() {
	case navMenuClose:
		m.timer.Restart(navMenuCloseDelay)
	case navMenuOpen:
		m.timer.Restart(navMenuOpenDelay)
	default:
		m.timer.Stop()
	}
}

type navMenuWant uint8

const (
	navMenuStay navMenuWant = iota
	navMenuClose
	navMenuOpen
)

func (m *NavigationMenu) wants() navMenuWant {
	want := m.pointer || m.inViewport
	switch {
	case !want && m.active >= 0:
		return navMenuClose
	case want && m.active < 0 && m.pending >= 0:
		return navMenuOpen
	}
	return navMenuStay
}

func (m *NavigationMenu) due() {
	switch m.wants() {
	case navMenuClose:
		m.dismiss()
	case navMenuOpen:
		m.show(m.pending, false)
	}
}

// show puts item i's panel in the viewport, opening it under the menu
// - grabbing the keyboard into it when the keyboard opened it.
func (m *NavigationMenu) show(i int, keyboard bool) {
	m.pending = -1
	for j, b := range m.triggers {
		b.SetState(StateChecked, j == i)
	}
	m.active = i
	m.viewport.Clear()
	m.viewport.Append(m.items[i].Content, true)
	b := m.triggers[i].Bounds()
	m.caret.SetTarget(float64(b.X+b.W/2), 1)
	if m.close != nil && !keyboard {
		return
	}
	if m.close != nil {
		m.close()
	}
	opts := PopoverOptions{NoGrab: !keyboard, Gap: PopoverGap(), OnClosed: m.closed}
	if keyboard {
		opts.Focus = firstFocusable(m.items[i].Content)
	}
	m.close = OpenPopover(m, m, m.viewport, opts)
}

// firstFocusable is the first widget under w that takes the focus.
func firstFocusable(w Widget) Widget {
	var first Widget
	focusWalker(w, func(x Widget) {
		if _, ok := x.(KeyActionHandler); ok && first == nil {
			first = x
		}
	})
	return first
}

// dismiss closes the open panel.
func (m *NavigationMenu) dismiss() {
	if m.close != nil {
		m.close()
	}
	m.closed()
}

// closed resets the menu once the panel is gone.
func (m *NavigationMenu) closed() {
	m.close = nil
	m.active = -1
	for _, b := range m.triggers {
		b.SetState(StateChecked, false)
	}
	m.caret.SetTarget(m.at[0], 0)
}

// InterceptKey implements KeyInterceptor: on a focused trigger, Enter,
// Space and Down open its panel with the keyboard in it, and Escape
// closes.
func (m *NavigationMenu) InterceptKey(target Widget, a KeyAction, _ Mods) bool {
	i := -1
	for j, b := range m.triggers {
		if Widget(b) == target {
			i = j
		}
	}
	switch {
	case a == KeyDismiss && m.active >= 0:
		m.dismiss()
		return true
	case i < 0 || m.items[i].Content == nil:
		return false
	case a == KeyEnter || a == KeySpace || a == KeyDown:
		m.show(i, true)
		return true
	}
	return false
}

// NavigateFocus implements FocusNavigator: Left and Right step between
// the triggers that can take focus.
func (m *NavigationMenu) NavigateFocus(target Widget, a KeyAction) Widget {
	switch a {
	case KeyRight:
		return MoveFocusAmong(m.triggers, target, FocusMoveNext)
	case KeyLeft:
		return MoveFocusAmong(m.triggers, target, FocusMovePrev)
	}
	return nil
}

// Paint draws the triggers, then the caret under the open one.
func (m *NavigationMenu) Paint(cv *render.Canvas) {
	m.composite.Paint(cv)
	if m.at[1] <= 0 {
		return
	}
	th := Current()
	x := m.at[0]
	y := float64(m.bounds.Y + m.bounds.H)
	ind := float64(th.Px(navMenuIndicator))
	h := float64(ind * m.at[1])
	p := &render.Path{}
	p.MoveTo(x-ind, y)
	p.LineTo(x, y-h)
	p.LineTo(x+ind, y)
	p.Close()
	cv.FillPath(p, th.Border)
}

// NewNavigationLinks is a navigation panel: a grid of cols columns of
// links, each its title over a muted description.
func NewNavigationLinks(face render.Font, cols int, links ...NavigationLink) *Grid {
	face = requireFace("widget.NewNavigationLinks", face)
	th := lengths()
	g := NewGrid(th.Px(navLinksGap), th.Px(navLinksGap))
	for i, l := range links {
		col := NewBox(Column, th.Px(navMenuGap), 0)
		title := NewLabel(TextFace{Font: face, Px: th.PxF(navMenuTextPx)}, l.Title, 0)
		title.AddClass(css.Heading)
		desc := NewLabel(TextFace{Font: face, Px: th.PxF(navMenuTextPx)}, l.Description, 0)
		desc.AddClass(css.Muted)
		desc.SetWrap(true)
		col.Append(title, false).Append(desc, false)
		b := NewButton(col, 0, 0)
		b.AddClass("link")
		b.OnClick = l.OnActivate
		g.Attach(newSizedCell(b, th.Px(navLinkWidth)), i%max(cols, 1), i/max(cols, 1), 1, 1)
	}
	return g
}
