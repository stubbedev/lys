package launcherview

import (
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// Spec is what a session's panel is built from.
type Spec struct {
	Font     render.Font
	Variants widget.VariantFunc
	Config   *config.Config
	Look     Look
	// Row builds the row at a list position as it comes into view.
	Row func(pos int) widget.Widget
	// Shows is what that row shows: one it built stays while there is a row
	// like it. Nil builds every row again at each SetRows.
	Shows func(pos int) Row
	// Side sits beside the list, nil for nothing.
	Side widget.Widget
	// OnQuery hears every edit of the field.
	OnQuery func(string)
}

// Session is a rofi session's panel content: the field, the message, the
// list with whatever sits beside it, the mode tabs and the footer.
type Session struct {
	*Chrome
	Content *widget.Box
	List    *List
	Frame   *widget.Box
	Tabs    *widget.Box
	look    Look
	font    render.Font
	tabs    []tab
}

// tab is one mode's button and what it reads.
type tab struct {
	name   string
	button *widget.Button
}

// NewSession builds the panel's content for spec, showing no rows.
func NewSession(spec Spec) *Session {
	px := ScaledPx(spec.Config)
	th := widget.Current()
	s := &Session{Chrome: NewChrome(spec.Font, spec.Variants, spec.Config, spec.OnQuery), look: spec.Look, font: spec.Font}
	s.SearchIcon.Show(SearchIconName)
	s.List = NewList(px(SearchRowHeight), RowMargin(px), Rows{Visible: spec.Look.Lines, Fixed: spec.Look.Fixed}, spec.Row, spec.Shows)
	s.Frame = widget.NewBox(widget.Column, 0, 0)
	s.Frame.AddClass("launcher-list")
	s.Frame.Append(s.List, true)
	body := widget.NewBox(widget.Row, 0, 0)
	body.Append(s.Frame, true)
	if spec.Side != nil {
		body.Append(spec.Side, false)
	}

	s.Tabs = widget.NewBox(widget.Row, 0, 0)
	s.Tabs.SetElement("togglegroup")
	s.Tabs.AddClass("launcher-tabs")
	s.Tabs.SetMargin(render.Insets{Left: th.Padding, Right: th.Padding, Bottom: th.Padding})
	s.Tabs.SetHomogeneous(true)
	s.Tabs.SetVisible(spec.Look.Sidebar)

	s.Content = widget.NewBox(widget.Column, 0, 0)
	s.Content.Append(s.Input, false)
	s.Content.Append(s.Buffer, false)
	s.Content.Append(s.Message, false)
	s.Content.Append(s.Sep, false)
	s.Content.Append(body, true)
	s.Content.Append(s.Tabs, false)
	s.Content.Append(s.Footer, false)
	return s
}

// Width is the panel's width before an output holds it in.
func (s *Session) Width() int { return s.look.Width }

// SetRows shows n rows, and the separator and the footer's hints while
// there are rows to act on, as the search panel does.
func (s *Session) SetRows(n int) {
	s.List.Reset(n)
	s.Sep.SetVisible(n > 0)
	s.Footer.SetVisible(n > 0)
	if n > 0 {
		s.ShowHints(FooterHint{"Enter", shelllocale.T("launcher-footer-select")}, CloseHint())
	}
}

// SetTabs makes one tab per mode, named as names says, the active one
// marked; pick hears which is clicked.
func (s *Session) SetTabs(modes []string, names map[string]string, active int, pick func(int)) {
	named := func(t tab, mode string) bool { return t.name == ModeName(mode, names) }
	if !slices.EqualFunc(s.tabs, modes, named) {
		s.makeTabs(modes, names)
	}
	for i, t := range s.tabs {
		t.button.SetClass("active", i == active)
		t.button.SetState(widget.StateChecked, i == active)
		t.button.OnClick = func() { pick(i) }
	}
}

func (s *Session) makeTabs(modes []string, names map[string]string) {
	s.Tabs.Clear()
	s.tabs = make([]tab, len(modes))
	for i, mode := range modes {
		name := ModeName(mode, names)
		b := widget.NewButton(widget.NewLabel(widget.TextFace{Font: s.font, Px: FontPx()}, name, 0), 0, 0)
		b.AddClass("launcher-tab")
		s.tabs[i] = tab{name: name, button: b}
		s.Tabs.Append(b, true)
	}
}

// ModeName is how the launcher names mode: as names says, else the mode
// itself.
func ModeName(mode string, names map[string]string) string {
	if shown, ok := names[mode]; ok {
		return shown
	}
	return mode
}

// TargetIn is the panel's size in an output, extra pixels wider than the
// look for what sits beside the list: as tall as its content, up to the
// room below where the panel sits.
func (s *Session) TargetIn(out render.Rect, extra int) (w, h int) {
	w = WidthIn(out, s.look.Width+extra)
	h = s.Content.Measure(widget.Column, w).Nat
	if out.H > 0 {
		h = min(h, RoomBelow(out))
	}
	return w, max(h, 1)
}

// PlaceIn is where the look puts a panel w by h in an output.
func (s *Session) PlaceIn(out render.Rect, w, h int) render.Rect {
	return Place(out, w, h, Placement{Location: s.look.Location, X: s.look.OffsetX, Y: s.look.OffsetY})
}
