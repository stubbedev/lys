package client

import (
	"path"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// placeLooks are the message and the icon of the places by their kinds; those
// with a Name go by that.
var placeLooks = [...]struct{ message, icon string }{
	PlaceAll:    {"notes-all", symbolic.FileText},
	PlaceToday:  {"notes-today", symbolic.CalendarClock},
	PlacePinned: {"notes-pinned-list", symbolic.Pin},
	PlaceFolder: {"notes-folders", symbolic.Folder},
	PlaceTag:    {"notes-tags", symbolic.Tag},
}

// title is what the place is called: a folder by its own name.
func (p Place) title() string {
	switch p.Kind {
	case PlaceFolder:
		return path.Base(p.Name)
	case PlaceTag:
		return "#" + p.Name
	default:
		return locale.T().Get(placeLooks[p.Kind].message)
	}
}

// sideRow is a place in the sidebar, how deep in folders, and how many notes
// it has, 0 for one that does not say.
type sideRow struct {
	place Place
	depth int
	notes int64
}

type sidebar struct {
	c    *Client
	root *widget.Box
	list *widget.ListBox
	rows []sideRow
	// telling is set while the list is told what is selected, rather than tells
	// it.
	telling bool
}

func newSidebar(c *Client) *sidebar {
	cfg := c.cfg
	s := &sidebar{c: c, list: widget.NewListBox()}
	s.list.RemoveClass(css.BoxedList)
	s.list.SetSeparators(false)
	s.list.AddClass("notes-places")
	s.list.SetAccessibleName(locale.T().Get("notes-places"))
	s.list.SetSelectionMode(widget.SelectionBrowse)
	s.list.SetHeaderFunc(s.header)
	s.list.OnSelectionChanged = func(rows []int) {
		if s.telling || len(rows) == 0 || rows[0] >= len(s.rows) {
			return
		}
		if p := s.rows[rows[0]].place; p != c.place() {
			c.show(p)
		}
	}
	s.list.OnActivate = func(int) { c.panes.close() }
	menu := widget.NewContextMenuAt(cfg.Font, s.list, func(at widget.Point) []widget.MenuItem {
		s.pick(at)
		return keymap.Items(locale.T(), c, s.list, []action{newFolderAction}, []action{renameFolderAction, deleteFolderAction})
	})
	scroll := widget.NewScroll(menu)
	scroll.VerticalOnly, scroll.FillX, scroll.FillY, scroll.ShowBars, scroll.Overlay = true, true, true, true, true
	s.root = widget.NewBox(widget.Column, 0, 0)
	s.root.AddClass("notes-sidebar")
	s.root.SetSizeRequest(cfg.Px(leastSidebarW), 0)
	pad := cfg.Space(tokens.SpaceSM)
	s.root.SetPadding(render.Insets{Top: pad, Right: pad, Bottom: pad, Left: pad})
	s.root.Append(scroll, true)
	s.refresh()
	return s
}

// header stands over the first folder and the first tag.
func (s *sidebar) header(r *widget.ListBoxRow) widget.Widget {
	i := r.Index()
	if i < 0 || i >= len(s.rows) {
		return nil
	}
	kind := s.rows[i].place.Kind
	if kind < PlaceFolder || i > 0 && s.rows[i-1].place.Kind == kind {
		return nil
	}
	cfg := s.c.cfg
	text := widget.NewLabel(cfg.Face(styling.Caption), locale.T().Get(placeLooks[kind].message), 0)
	text.AddClass(css.CaptionHeading, css.DimLabel)
	line := widget.NewBox(widget.Row, 0, 0)
	line.AddClass("notes-places-heading")
	line.AppendAligned(text, true, widget.AlignCenter)
	return line
}

func (s *sidebar) placeRows() []sideRow {
	rows := []sideRow{{place: Place{}}, {place: Place{Kind: PlaceToday}}, {place: Place{Kind: PlacePinned}}}
	for _, f := range s.c.folders {
		rows = append(rows, sideRow{place: Place{Kind: PlaceFolder, Name: f.Path}, depth: strings.Count(f.Path, "/"), notes: f.Notes})
	}
	for _, t := range s.c.tags {
		rows = append(rows, sideRow{place: Place{Kind: PlaceTag, Name: t.Name}, notes: t.Notes})
	}
	return rows
}

// refresh shows the folders and the tags there are now. The window goes to all
// notes from a place that is gone.
func (s *sidebar) refresh() {
	rows := s.placeRows()
	if slices.Equal(rows, s.rows) {
		return
	}
	s.telling = true
	defer func() { s.telling = false }()
	for i := range slices.Backward(s.rows) {
		s.list.RemoveAt(i)
	}
	s.rows = rows
	for _, r := range rows {
		s.list.Append(s.row(r))
	}
	s.list.InvalidateHeaders()
	s.telling = false
	if at := s.c.place(); !s.mark(at) && s.c.folders != nil {
		s.c.show(Place{})
	}
}

// mark shows that the notes of p are listed, false for a place without a row.
func (s *sidebar) mark(p Place) bool {
	at := slices.IndexFunc(s.rows, func(r sideRow) bool { return r.place == p })
	if at < 0 {
		return false
	}
	s.telling = true
	defer func() { s.telling = false }()
	s.list.Select(at)
	return true
}

// picked is the folder selected, false for another place.
func (s *sidebar) picked() (string, bool) {
	p := s.c.place()
	return p.Name, p.Kind == PlaceFolder
}

func (s *sidebar) row(r sideRow) widget.Widget {
	cfg := s.c.cfg
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	line.AddClass("notes-place")
	pad := cfg.Space(tokens.SpaceXS)
	line.SetPadding(render.Insets{Top: pad, Bottom: pad, Left: cfg.Space(tokens.SpaceSM) + r.depth*cfg.Space(tokens.SpaceMD), Right: cfg.Space(tokens.SpaceSM)})
	line.AppendAligned(cfg.Icon(placeLooks[r.place.Kind].icon), false, widget.AlignCenter)
	title := r.place.title()
	name := widget.NewLabel(cfg.Face(styling.Body), title, 0)
	name.SetEllipsize(widget.EllipsizeEnd)
	line.AppendAligned(name, true, widget.AlignCenter)
	said := title
	if r.notes > 0 {
		count := widget.NewLabel(cfg.Face(styling.Caption), shelllocale.Desktop().Integer(r.notes), 0)
		count.AddClass(css.Caption, css.DimLabel, css.Numeric)
		line.AppendAligned(count, false, widget.AlignCenter)
		said += ", " + locale.T().Get("notes-count", i18n.Int("count", r.notes))
	}
	line.SetAccessibleName(said)
	if r.place.Kind == PlaceFolder || r.place.Kind == PlaceAll {
		return &placeDrop{Box: line, c: s.c, folder: r.place.Name}
	}
	return line
}

// placeDrop is a folder in the sidebar, which notes are moved to by dropping
// them on it.
type placeDrop struct {
	*widget.Box
	c      *Client
	folder string
}

const placeDropping = "notes-dropping"

// DragEnter implements widget.DragEnterer.
func (d *placeDrop) DragEnter(mimes []string, _ widget.Point) string {
	if d.c.dragged == nil || len(mimes) == 0 {
		return ""
	}
	d.SetClass(placeDropping, true)
	return mimes[0]
}

// DragLeave implements widget.DragLeaver.
func (d *placeDrop) DragLeave() { d.SetClass(placeDropping, false) }

// Drop implements widget.Dropper.
func (d *placeDrop) Drop(string, []byte, widget.Point) {
	d.DragLeave()
	d.c.move(d.c.dragged, d.folder)
}

// pick lists the place at a point, so that the menu there is about it.
func (s *sidebar) pick(at widget.Point) {
	for i := range s.rows {
		if s.list.RowAt(i).Bounds().Contains(at.X, at.Y) && i != s.list.Selected() {
			s.list.Select(i)
			return
		}
	}
}

// anchor is the place that is listed, for a question about it.
func (s *sidebar) anchor() widget.Boundser {
	if at := s.list.RowAt(s.list.Selected()); at != nil && s.c.panes.sidebarShows() {
		return at
	}
	return s.c.list.anchor()
}
