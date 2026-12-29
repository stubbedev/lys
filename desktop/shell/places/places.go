// Package places is the list in a window's sidebar of where to look: rows under
// headings, one of them chosen, and some that take what is dropped on them.
package places

import (
	"cmp"
	"slices"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// Row is a place of the key K.
type Row[K comparable] struct {
	Key K
	// Icon stands before the Title, none for "".
	Icon  string
	Title string
	// Quiet is a row that is no place, but does something about them.
	Quiet bool
	// Heading stands over the first of the rows next to each other that have it.
	// A row without one that follows others with one stands apart from them.
	Heading string
	// Depth is how deep in others the place is.
	Depth int
	// Count is what a badge says, "" for none, and Said what is read out after
	// the Title.
	Count, Said string
	// Class is how the badge looks, "" for no more than a count.
	Class string
	// Sign is what goes on there, Mark an icon at the end, "" for none, and Why
	// what the two say.
	Sign      Sign
	Mark, Why string
	// Under has a row without an Icon stand under the words of those with one.
	Under bool
	// Edits has Config.Edit stand in the row.
	Edits bool
	// Acts has a button for Config.Menu take the place of what stands at the end
	// while the pointer is on the row.
	Acts bool
}

// Sign is what goes on in a place.
type Sign uint8

// Nothing goes on, something does, or there is something to see.
const (
	SignNone Sign = iota
	SignBusy
	SignNews
)

// newsPx is the size of the sign of news, in pixels at scale 1.
const newsPx = 8

// sign is the widget of s, nil for SignNone.
func (cfg Config[K]) sign(s Sign) widget.Widget {
	switch s {
	case SignBusy:
		ring := widget.NewProgressRing(0)
		ring.AddClass("place-busy")
		ring.SetSpinning(true)
		return ring
	case SignNews:
		dot := widget.NewBox(widget.Row, 0, 0)
		dot.SetSizeRequest(cfg.Px(newsPx), cfg.Px(newsPx))
		dot.AddClass("status-dot", "info")
		return dot
	case SignNone:
	}
	return nil
}

// signed has a sign in the column that all of them share.
func signed(sign widget.Widget) widget.Widget {
	column := widget.NewBox(widget.Row, 0, 0)
	column.AddClass("place-sign")
	column.AppendAligned(sign, false, widget.AlignCenter)
	return column
}

// Config is what Places are made of.
type Config[K comparable] struct {
	widgets.Metrics
	// Name is what the list is called.
	Name string
	// Show goes to a place, and Activate goes on from the one chosen.
	Show     func(K)
	Activate func()
	// Head is what stands over the rows of a heading, made of the line that has
	// its words and the key of the first of them; nil for the line alone.
	Head func(first K, line *widget.Box) widget.Widget
	// Edit is what the place is written anew with, where a row Edits.
	Edit func(K) widget.Widget
	// Menu is what can be done about the place chosen.
	Menu func(at widget.Widget) []widget.MenuItem
	// MenuName is what the button for the Menu is called, where a row Acts.
	MenuName string
	// Takes is the type a place takes of what is dragged, "" for nothing, and
	// Drop what is dropped on it.
	Takes func(k K, mimes []string) string
	Drop  func(k K, mime string, data []byte)
}

// Places is the list.
type Places[K comparable] struct {
	Root *widget.Box
	List *widget.ListBox
	cfg  Config[K]
	rows []Row[K]
	// telling is set while the list is told what is chosen, rather than tells
	// it.
	telling bool
}

// New is a list of no places yet.
func New[K comparable](cfg Config[K]) *Places[K] {
	s := &Places[K]{cfg: cfg, List: widget.NewListBox(), Root: widget.NewBox(widget.Column, 0, 0)}
	s.List.RemoveClass(css.BoxedList)
	s.List.SetSeparators(false)
	s.List.AddClass("places")
	s.List.SetAccessibleName(cfg.Name)
	s.List.SetSelectionMode(widget.SelectionBrowse)
	s.List.SetHeaderFunc(s.header)
	s.List.OnSelectionChanged = func(rows []int) {
		if !s.telling && len(rows) > 0 && rows[0] < len(s.rows) {
			cfg.Show(s.rows[rows[0]].Key)
		}
	}
	s.List.OnActivate = func(int) { cfg.Activate() }
	menu := widget.NewContextMenuAt(cfg.Font, s.List, func(at widget.Point) []widget.MenuItem {
		s.pick(at)
		return cfg.Menu(s.List)
	})
	scroll := widget.NewScroll(menu)
	scroll.VerticalOnly, scroll.FillX, scroll.FillY, scroll.ShowBars, scroll.Overlay = true, true, true, true, true
	pad := cfg.Space(tokens.SpaceSM)
	s.Root.SetPadding(render.Insets{Top: pad, Right: pad, Bottom: pad, Left: pad})
	s.Root.Append(scroll, true)
	return s
}

// pick chooses the place at a point, so that the menu there is about it.
func (s *Places[K]) pick(at widget.Point) {
	for i := range s.rows {
		if s.List.RowAt(i).Bounds().Contains(at.X, at.Y) && i != s.List.Selected() {
			s.List.Select(i)
			return
		}
	}
}

func (s *Places[K]) header(r *widget.ListBoxRow) widget.Widget {
	i := r.Index()
	if i < 0 || i >= len(s.rows) {
		return nil
	}
	heading := s.rows[i].Heading
	if i > 0 && s.rows[i-1].Heading == heading || i == 0 && heading == "" {
		return nil
	}
	if heading == "" {
		gap := widget.NewBox(widget.Row, 0, 0)
		gap.SetSizeRequest(0, s.cfg.Space(tokens.SpaceLG))
		return gap
	}
	text := widget.NewLabel(s.cfg.Face(styling.Caption), heading, 0)
	text.AddClass(css.CaptionHeading, css.DimLabel)
	text.SetEllipsize(widget.EllipsizeEnd)
	line := widget.NewBox(widget.Row, 0, 0)
	line.AddClass("places-heading")
	line.AppendAligned(text, true, widget.AlignCenter)
	if s.cfg.Head == nil {
		return line
	}
	return s.cfg.Head(s.rows[i].Key, line)
}

// Become has the list hold rows, and reports whether they are others. Places
// that stay where they are keep their rows, but for those that say something
// else.
func (s *Places[K]) Become(rows []Row[K]) bool {
	if slices.Equal(rows, s.rows) {
		return false
	}
	s.telling = true
	defer func() { s.telling = false }()
	if slices.EqualFunc(rows, s.rows, func(a, b Row[K]) bool { return a.Key == b.Key }) {
		old, chosen := s.rows, s.List.Selected()
		s.rows = rows
		for i, r := range rows {
			if r != old[i] {
				s.List.RemoveAt(i)
				s.List.Insert(i, s.row(r))
			}
		}
		s.List.InvalidateHeaders()
		s.List.Select(chosen)
		return true
	}
	for i := range slices.Backward(s.rows) {
		s.List.RemoveAt(i)
	}
	s.rows = rows
	for _, r := range rows {
		s.List.Append(s.row(r))
	}
	s.List.InvalidateHeaders()
	return true
}

// Index is the row of the place of k, false for one without.
func (s *Places[K]) Index(k K) (int, bool) {
	at := slices.IndexFunc(s.rows, func(r Row[K]) bool { return r.Key == k })
	return at, at >= 0
}

// Mark shows that the place of k is chosen, false for one without a row.
func (s *Places[K]) Mark(k K) bool {
	at, there := s.Index(k)
	if !there {
		return false
	}
	s.telling = true
	defer func() { s.telling = false }()
	s.List.Select(at)
	return true
}

// Unmark shows that none of the places is chosen, for a list that may have
// none.
func (s *Places[K]) Unmark() {
	s.telling = true
	defer func() { s.telling = false }()
	s.List.UnselectAll()
}

// Rows are the places as they are listed.
func (s *Places[K]) Rows() []Row[K] { return s.rows }

// Chosen is where the place that is chosen shows, false for none.
func (s *Places[K]) Chosen() (widget.Boundser, bool) {
	at := s.List.RowAt(s.List.Selected())
	return at, at != nil
}

func (s *Places[K]) row(r Row[K]) widget.Widget {
	cfg := s.cfg
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	line.AddClass("place")
	pad := cfg.Space(tokens.SpaceXS)
	left := cfg.Space(tokens.SpaceSM) + r.Depth*cfg.Space(tokens.SpaceMD)
	if r.Under {
		left += int(cfg.IconPx()) + cfg.Space(tokens.SpaceSM)
	}
	line.SetPadding(render.Insets{Top: pad, Bottom: pad, Left: left, Right: cfg.Space(tokens.SpaceSM)})
	if r.Edits {
		line.AppendAligned(cfg.Edit(r.Key), true, widget.AlignCenter)
		return line
	}
	if r.Icon != "" {
		line.AppendAligned(cfg.Icon(r.Icon), false, widget.AlignCenter)
	}
	name := widget.NewLabel(cfg.Face(styling.Body), r.Title, 0)
	name.SetClass(css.DimLabel, r.Quiet)
	name.SetEllipsize(widget.EllipsizeEnd)
	line.AppendAligned(name, true, widget.AlignCenter)
	said := r.Title
	end := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	if r.Count != "" {
		count := widget.NewLabel(cfg.Face(styling.Caption), r.Count, 0)
		count.AddClass(css.Caption, cmp.Or(r.Class, css.DimLabel), css.Numeric)
		end.AppendAligned(count, false, widget.AlignCenter)
	}
	if r.Said != "" {
		said += ", " + r.Said
	}
	if sign := cfg.sign(r.Sign); sign != nil {
		end.AppendAligned(signed(sign), false, widget.AlignCenter)
	}
	if r.Mark != "" {
		mark := cfg.Icon(r.Mark)
		mark.AddClass("place-mark")
		mark.SetTooltip(r.Why)
		end.AppendAligned(signed(mark), false, widget.AlignCenter)
	}
	if r.Why != "" {
		line.SetTooltip(r.Why)
		said += ", " + r.Why
	}
	switch {
	case r.Acts:
		line.AppendAligned(s.acting(r.Key, end), false, widget.AlignCenter)
	case len(end.Children()) > 0:
		line.AppendAligned(end, false, widget.AlignCenter)
	}
	line.SetAccessibleName(said)
	return &placeDrop[K]{Box: line, cfg: &s.cfg, key: r.Key}
}

// acting is the end of the row of k with the button for its menu, one of which
// shows.
func (s *Places[K]) acting(k K, end *widget.Box) widget.Widget {
	end.AddClass("place-end")
	more := widget.NewButton(s.cfg.Icon(symbolic.Ellipsis), 0, 0)
	more.AddClass("place-more", css.Ghost, css.Icon, css.Small)
	more.SetAccessibleName(s.cfg.MenuName)
	more.SetTooltip(s.cfg.MenuName)
	more.SetFocusOnClick(false)
	more.OnClick = func() {
		if at, there := s.Index(k); there {
			s.List.Select(at)
			widget.OpenMenu(more, more, s.cfg.Face(styling.Body), s.cfg.Menu(more), widget.MenuOptions{Gap: widget.PopoverGap()})
		}
	}
	both := widget.NewOverlay()
	both.AppendAligned(end, widget.AlignEnd, widget.AlignCenter)
	both.AppendAligned(more, widget.AlignEnd, widget.AlignCenter)
	return both
}

// placeDrop is a row that what it takes is dropped on.
type placeDrop[K comparable] struct {
	*widget.Box
	cfg *Config[K]
	key K
}

const dropping = "place-dropping"

// DragEnter implements widget.DragEnterer.
func (d *placeDrop[K]) DragEnter(mimes []string, _ widget.Point) string {
	mime := d.cfg.Takes(d.key, mimes)
	if mime != "" {
		d.SetClass(dropping, true)
	}
	return mime
}

// DragLeave implements widget.DragLeaver.
func (d *placeDrop[K]) DragLeave() { d.SetClass(dropping, false) }

// Drop implements widget.Dropper.
func (d *placeDrop[K]) Drop(mime string, data []byte, _ widget.Point) {
	d.DragLeave()
	d.cfg.Drop(d.key, mime, data)
}
